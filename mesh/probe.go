package mesh

import (
    "context"
    "errors"
    "io"
    "net"
    "time"
)

// The preface is carried inside tsnet after checking the stable peer ID.
// A probe must not connect to the desktop engine or trigger a login prompt.
func preface(c net.Conn, probe bool) error {
    c.SetDeadline(time.Now().Add(4*time.Second))
    defer c.SetDeadline(time.Time{})
    op := "PD1D"
    if probe { op = "PD1P" }
    if _,err := io.WriteString(c,op); err != nil { return err }
    if !probe { return nil }
    var ack [2]byte
    if _,err := io.ReadFull(c,ack[:]); err != nil { return err }
    if string(ack[:])!="OK" { return errors.New("unexpected probe result") }
    return nil
}

func readRequest(c net.Conn) bool {
    c.SetDeadline(time.Now().Add(4*time.Second))
    defer c.SetDeadline(time.Time{})
    var msg [4]byte
    if _,err := io.ReadFull(c,msg[:]); err != nil {return false}
    switch string(msg[:]) {
    case "PD1P":
        _,_ = io.WriteString(c,"OK")
    case "PD1D":
        return true
    }
    return false
}

// Each selection has its own lifetime. Late responses cannot authorize a new peer.
func (n *Node) Probe() bool {
    n.mu.Lock()
    defer n.mu.Unlock()
    if n.dialProbe == nil || n.info.Local == "" || n.info.Check=="Checking" {return false}
    check := n.dialProbe
    epoch := n.epoch
    n.info.Check = "Checking"
    n.info.Millis = 0
    go func() {
        start := time.Now()
        err := check()
        n.mu.Lock()
        defer n.mu.Unlock()
        if epoch != n.epoch { return }
        if err != nil { n.info.Check="Unavailable";return }
        n.info.Check="Ready"
        n.info.Millis = time.Since(start).Milliseconds()
    }()
    return true
}

func probeFunc(ctx context.Context,dial dialer) func()error {
    return func()error {
        limit,cancel := context.WithTimeout(ctx,4*time.Second)
        defer cancel()
        c,err:=dial(limit,nil)
        if err!=nil{return err}
        defer c.Close()
        stop:=context.AfterFunc(limit,func(){c.Close()})
        defer stop()
        return preface(c,true)
    }
}
