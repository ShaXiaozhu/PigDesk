package main

import (
 "archive/zip"
 "bytes"
 "crypto/ed25519"
 "crypto/sha256"
 "encoding/base64"
 "fmt"
 "os"
 "path/filepath"
 "testing"
)

func TestExtract(t *testing.T) {
 root:=t.TempDir()
 pub,priv,err:=ed25519.GenerateKey(nil);must(err)
 must(os.WriteFile(filepath.Join(root,"pigdesk.pub"),pub,0600))
 for _,extra:=range []string{"safe","../outside","evil:stream","unsigned"} {
  var buf bytes.Buffer
  z:=zip.NewWriter(&buf)
  for _,name:=range []string{"pigupdate.exe","rustdesk.exe","pigdesk.dll","librustdesk.dll","data/app.so","pigdesk.pub",extra} {
   w,e:=z.Create(name);must(e);_,e=w.Write(pub);must(e)
  }
  must(z.Close())
  file:=filepath.Join(root,"test.zip")
  must(os.WriteFile(file,buf.Bytes(),0600))
  sig:=ed25519.Sign(priv,[]byte(fmt.Sprintf("PigDesk/0.1.19+1/%x",sha256.Sum256(buf.Bytes()))))
  if extra=="unsigned" { sig[0]^=1 }
  func(){
   defer func(){ if (recover()==nil)!=(extra=="safe") { t.Fatal(extra) } }()
   extract(root,t.TempDir(),file,"0.1.19+1",base64.StdEncoding.EncodeToString(sig))
  }()
 }
}
