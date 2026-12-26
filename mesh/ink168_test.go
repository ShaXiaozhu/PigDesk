package mesh

import (
    "bytes"
    "compress/zlib"
    "encoding/binary"
    "io"
    "slices"
    "testing"
    "time"
)

// Vary the number of paper pixels before each run. Every possible offset
// of the compact change mask must work, including a final partial byte.
func TestRelayInkRowMasks168(t *testing.T) {
    const w,h=512,48
    for offset:=0;offset<8;offset++ {
        src:=bytes.Repeat([]byte{203,205,207,255},w*h)
        for row:=0;row<h;row++ {
            for x:=offset;x<257;x++ {
                if x>=32 && (x+row)%5==0 {continue}
                color:=byte(x/8)
                if x>32 {color=byte(x*13+row)}
                copy(src[4*(row*w+x):],[]byte{color,byte(row),color,255})
            }
        }
        var writer inkWriter
        pkt:=writer.encode(src,w,h,0)
        dst:=make([]byte,len(src))
        if len(pkt)<11||!decodeInk(pkt,dst,false)||!bytes.Equal(src,dst) {t.Fatal("reference",offset)}
        clear(dst)
        if !DecodeInk(pkt,dst)||!bytes.Equal(src,dst){t.Fatal("row decoder",offset)}
        if DecodeInk(pkt[:len(pkt)-1],dst)||DecodeInk(pkt,dst[:len(dst)-4]){t.Fatal("truncated",offset)}
        z,err:=zlib.NewReader(bytes.NewReader(pkt[10:]))
        if err!=nil {t.Fatal(err)}
        raw,err:=io.ReadAll(z)
        if err!=nil {t.Fatal(err)}
        if err=z.Close();err!=nil {t.Fatal(err)}
        for _,bad:=range [][]byte{raw[:len(raw)-3],append(bytes.Clone(raw),1,2,3)} {
            var out bytes.Buffer
            hdr:=bytes.Clone(pkt[:10])
            binary.BigEndian.PutUint32(hdr[6:],uint32(len(bad)))
            out.Write(hdr)
            enc:=zlib.NewWriter(&out)
            if _,err=enc.Write(bad);err!=nil {t.Fatal(err)}
            if err=enc.Close();err!=nil {t.Fatal(err)}
            if DecodeInk(out.Bytes(),dst)||decodeInk(out.Bytes(),dst,false) {t.Fatal("delta mismatch",offset)}
        }
    }
}

// Both decoders receive the exact same production wire bytes. Batches
// avoid zero-length measurements on systems with a coarse clock.
func TestRelayInkRowSpeed168(t *testing.T) {
    const w,h=1920,48
    p:=editorVideo().bands.pixels
    for _,row:=range []int{0,120} {
        src:=p[row*w*4:(row+h)*w*4]
        writer:=inkWriter{vertical:true,planar:true,fastMasks:true}
        pkt:=bytes.Clone(writer.encode(src,w,h,0))
        original:=bytes.Clone(pkt)
        dst:=make([]byte,len(src))
        const repeats=256
        var elapsed [2][]int64
        for block:=0;block<10;block++ {
            for i:=0;i<2;i++ {
                mode:=(block+i)%2
                clear(dst)
                start:=time.Now()
                for run:=0;run<repeats;run++ {
                    if !decodeInk(pkt,dst,mode==1){t.Fatal("decode",mode,row)}
                }
                us:=time.Since(start).Microseconds()/repeats
                if !bytes.Equal(dst,src)||!bytes.Equal(pkt,original){t.Fatal("pixel or packet mismatch",mode,row)}
                if block>0 {elapsed[mode]=append(elapsed[mode],us)}
            }
        }
        slices.Sort(elapsed[0])
        slices.Sort(elapsed[1])
        t.Logf("speed168 row=%d bytes=%d medianUs scalar=%d grouped=%d wireEqual=true pixelExact=true",row,len(pkt),elapsed[0][4],elapsed[1][4])
    }
}
