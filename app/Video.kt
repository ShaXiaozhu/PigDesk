package io.github.shaxiaozhu.pigdesk

import android.media.MediaCodec
import android.media.MediaCodecList
import android.media.MediaFormat
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import android.view.Surface
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import io.flutter.view.TextureRegistry

internal class PigVideo(private val engine: FlutterEngine) {
    private val thread=HandlerThread("PigDeskVideo").apply { start() }
    private val work=Handler(thread.looper)
    private val channel=MethodChannel(engine.dartExecutor.binaryMessenger,"pigdesk/video")
    private var texture:TextureRegistry.SurfaceTextureEntry?=null
    private var surface:Surface?=null
    private var codec:MediaCodec?=null
    private var frames=0
    private val slots=java.util.ArrayDeque<Int>()
    private val main=Handler(android.os.Looper.getMainLooper())
    private var waiting:Pair<ByteArray,MethodChannel.Result>?=null
    private val timeout=Runnable { if(waiting!=null)release() }

    // All decoder state lives on the video looper. Flutter sends only one
    // unresolved frame at a time, so input pressure cannot grow a Java queue.
    private fun feed(){
        val request=waiting?:return
        val c=codec
        if(c==null){release();return}
        val i=slots.pollFirst()?:return
        try{
            val data=request.first
            c.getInputBuffer(i)!!.apply { clear();put(data) }
            c.queueInputBuffer(i,0,data.size,System.nanoTime()/1000,0)
        }catch(e:Exception){release();return}
        work.removeCallbacks(timeout)
        waiting=null
        request.second.success(frames)
    }
    private fun callbacks(textureId:Long)=object:MediaCodec.Callback(){
        override fun onInputBufferAvailable(c:MediaCodec,index:Int){
            if(c!==codec)return
            slots.addLast(index)
            feed()
        }
        override fun onOutputFormatChanged(c:MediaCodec,fmt:MediaFormat){
            if(c!==codec)return
            try{
                check(fmt.getInteger(MediaFormat.KEY_WIDTH) in 1..4096 &&
                      fmt.getInteger(MediaFormat.KEY_HEIGHT) in 1..4096)
            }catch(e:Exception){release()}
        }
        override fun onOutputBufferAvailable(c:MediaCodec,index:Int,info:MediaCodec.BufferInfo){
            if(c!==codec)return
            try{
                val render=info.flags and MediaCodec.BUFFER_FLAG_CODEC_CONFIG == 0
                c.releaseOutputBuffer(index,render)
                if(render && ++frames==1){
                    main.post { if(texture?.id()==textureId)channel.invokeMethod("visible",textureId) }
                }
            }catch(e:Exception){release()}
        }
        override fun onError(c:MediaCodec,e:MediaCodec.CodecException){
            if(c===codec)release()
        }
    }
    init {
        channel.setMethodCallHandler { call,result ->
            if(call.method=="start"){
                val w=call.argument<Int>("width")?:0
                val h=call.argument<Int>("height")?:0
                if(w !in 2..3840||h !in 2..3840||w*h>8294400||Build.VERSION.SDK_INT<29){
                    result.success(-1L)
                }else{
                    val entry=engine.renderer.createSurfaceTexture()
                    entry.surfaceTexture().setDefaultBufferSize(w,h)
                    val old=texture
                    texture=entry
                    work.post {
                        release()
                        old?.let { Handler(android.os.Looper.getMainLooper()).post{it.release()} }
                        try {
                            val mime="video/avc"
                            val info=MediaCodecList(MediaCodecList.REGULAR_CODECS).codecInfos.first{
                                !it.isEncoder && it.isHardwareAccelerated && it.supportedTypes.contains(mime) &&
                                it.getCapabilitiesForType(mime).videoCapabilities!!.isSizeSupported(w,h)
                            }
                            val format=MediaFormat.createVideoFormat(mime,w,h)
                            if(Build.VERSION.SDK_INT>=30 && info.getCapabilitiesForType(mime).isFeatureSupported("low-latency"))
                                format.setInteger("low-latency",1)
                            surface=Surface(entry.surfaceTexture())
                            val c=MediaCodec.createByCodecName(info.name)
                            codec=c
                            c.setCallback(callbacks(entry.id()),work)
                            c.configure(format,surface,null,0)
                            c.start()
                            result.success(entry.id())
                        }catch(e:Exception){release();result.success(-1L)}
                    }
                }
            }else if(call.method=="frame"){
                val data=call.arguments as ByteArray
                work.post {
                    if(waiting!=null || codec==null){result.success(-1)}
                    else{
                        waiting=Pair(data,result)
                        if(slots.isEmpty())work.postDelayed(timeout,120)
                        feed()
                    }
                }
            }else if(call.method=="stop"){stop();result.success(true)}
            else result.notImplemented()
        }
    }
    private fun release(){
        work.removeCallbacks(timeout)
        val pending=waiting
        waiting=null;slots.clear()
        val old=codec
        codec=null
        try{old?.release()}catch(_:Exception){}
        surface?.release();surface=null;frames=0
        pending?.second?.success(-1)
    }
    private fun stop(){
        val old=texture;texture=null
        work.post{release();Handler(android.os.Looper.getMainLooper()).post{old?.release()}}
    }
    fun close(){channel.setMethodCallHandler(null);stop();thread.quitSafely()}
}
