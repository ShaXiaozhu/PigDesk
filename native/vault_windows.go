package main

// #include <stdlib.h>
import "C"

import (
 "encoding/base64"
 "unsafe"
 "golang.org/x/sys/windows"
)

func blob(b []byte) windows.DataBlob {
 return windows.DataBlob{Size:uint32(len(b)),Data:&b[0]}
}
func protectPair(pair,value string,encrypt bool)(string,error){
 raw:=[]byte(value)
 if !encrypt{
  var err error
  raw,err=base64.StdEncoding.DecodeString(value)
  if err!=nil || len(raw)==0 {return "",windows.ERROR_INVALID_DATA}
 }
 if pair==""||len(raw)==0{return "",windows.ERROR_INVALID_DATA}
 defer clear(raw)
 in:=blob(raw)
 entropy:=blob([]byte("PigDesk-account-v1/"+pair))
 var out windows.DataBlob
 var err error
 if encrypt{
  err=windows.CryptProtectData(&in,nil,&entropy,0,nil,windows.CRYPTPROTECT_UI_FORBIDDEN,&out)
 }else{
  err=windows.CryptUnprotectData(&in,nil,&entropy,0,nil,windows.CRYPTPROTECT_UI_FORBIDDEN,&out)
 }
 if err!=nil{return "",err}
 defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
 bytes:=unsafe.Slice(out.Data,int(out.Size))
 defer clear(bytes)
 if encrypt{return base64.StdEncoding.EncodeToString(bytes),nil}
 return string(bytes),nil
}

//export PigProtect
func PigProtect(pair,value *C.char,encrypt C.int)*C.char{
 if pair==nil || value==nil{return nil}
 result,err:=protectPair(C.GoString(pair),C.GoString(value),encrypt!=0)
 if err!=nil{return nil}
 return C.CString(result)
}
