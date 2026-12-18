//go:build !windows
package mesh
import "errors"
type captureState struct{}
func(*captureState)capture(video)[]byte{return nil}
func control(byte,uint16,uint16){}
func loopback()(func()[]byte,func(),error){return nil,nil,errors.New("unsupported")}
func Play([]byte)bool{return false}
func screens()([]display,display){s:=display{0,0,1920,1080};return []display{s},s}
func endEncode(){}

func textFocused()bool{return false}
