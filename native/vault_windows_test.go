package main

import "testing"
func TestWindowsVault(t *testing.T){
 v,err:=protectPair("a:b","fixture",true)
 if err!=nil||v==""||v=="fixture"{t.Fatal("protect")}
 if _,err=protectPair("a:c",v,false);err==nil{t.Fatal("wrong peer accepted")}
 if s,err:=protectPair("a:b",v,false);err!=nil||s!="fixture"{t.Fatal("decrypt")}
}
