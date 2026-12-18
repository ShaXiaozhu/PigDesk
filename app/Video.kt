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
                            c.configure(format,surface,null,0)
                            c.start()
                            result.success(entry.id())
                        }catch(e:Exception){release();result.success(-1L)}
                    }
                }
            }else if(call.method=="frame"){
                val data=call.arguments as ByteArray
                work.post {
                    try{
                        val c=checkNotNull(codec)
                        val buf=MediaCodec.BufferInfo()
                        fun drain(wait:Long):Int{
                            val index=c.dequeueOutputBuffer(buf,wait)
                            if(index>=0){
                                val fmt=c.outputFormat
                                check(fmt.getInteger("width")<=4096 && fmt.getInteger("height")<=4096)
                                c.releaseOutputBuffer(index,true)
                                frames++
                            }
                            return index
                        }
                        while(drain(0)>=0){}
                        val i=c.dequeueInputBuffer(12000)
                        check(i>=0)
                        c.getInputBuffer(i)!!.apply { clear();put(data) }
                        c.queueInputBuffer(i,0,data.size,System.nanoTime()/1000,0)
                        drain(3000)
                        result.success(frames)
                    }catch(e:Exception){release();result.success(-1)}
                }
            }else if(call.method=="stop"){stop();result.success(true)}
            else result.notImplemented()
        }
    }
    private fun release(){
        try{codec?.release()}catch(_:Exception){}
        codec=null;surface?.release();surface=null;frames=0
    }
    private fun stop(){
        val old=texture;texture=null
        work.post{release();Handler(android.os.Looper.getMainLooper()).post{old?.release()}}
    }
    fun close(){channel.setMethodCallHandler(null);stop();thread.quitSafely()}
}
