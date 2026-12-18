//go:build !windows
package mesh
func capture()[]byte{return nil}
func releaseInput(){}
func control(byte,uint16,uint16){}
