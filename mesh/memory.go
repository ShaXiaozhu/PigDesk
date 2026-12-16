package mesh

import (
    "encoding/json"
    "os"
    "path/filepath"
)

type bookmark struct {
    Owner string
    Peer  string
}

func loadBookmark(dir string) bookmark {
    var b bookmark
    data, err := os.ReadFile(filepath.Join(dir, "favorite.json"))
    if err != nil || json.Unmarshal(data, &b) != nil || b.Owner == "" {
        return bookmark{}
    }
    return b
}

// Only an identifier is saved. Loading it never opens an inbound listener.
func (n *Node) remember(id string) error {
    if n.dir == "" { return nil }
    path := filepath.Join(n.dir, "favorite.json")
    if id == "" {
        n.saved = bookmark{}
        n.info.Saved = ""
        if err := os.Remove(path); err != nil && !os.IsNotExist(err) { return err }
        return nil
    }
    b := bookmark{Owner:n.info.Self, Peer:id}
    data, err := json.Marshal(b)
    if err != nil { return err }
    f, err := os.CreateTemp(n.dir, ".favorite-*")
    if err != nil { return err }
    defer os.Remove(f.Name())
    _, err = f.Write(data)
    closeErr := f.Close()
    if err != nil { return err }
    if closeErr != nil { return closeErr }
    if err := os.Rename(f.Name(), path); err != nil { return err }
    n.saved, n.info.Saved = b, id
    return nil
}
