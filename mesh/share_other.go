//go:build !windows
package mesh
import "errors"
func capture(profile)[]byte{return nil}
func control(byte,uint16,uint16){}
func loopback()(func()[]byte,func(),error){return nil,nil,errors.New("unsupported")}
func Play([]byte)bool{return false}
