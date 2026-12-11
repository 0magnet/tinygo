//go:build !tinygo.wasi && !js

package os

func (f *File) setOpenDir() {}
