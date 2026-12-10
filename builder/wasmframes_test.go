package builder

import (
	"bytes"
	"testing"
)

func wasmSection(id byte, content []byte) []byte {
	return append(appendLEB([]byte{id}, uint64(len(content))), content...)
}

func wasmBody(code []byte) []byte {
	body := append([]byte{1, 1, 0x7f}, code...) // one i32 local
	return append(appendLEB(nil, uint64(len(body))), body...)
}

const framePrologue = 9 // global.get, i32.const 32, i32.sub, local.tee 0, global.set

// frameCode allocates a 32 byte frame in local 0, runs call, and frees the
// frame again.
func frameCode(call ...byte) []byte {
	code := []byte{0x23, 0x00, 0x41, 0x20, 0x6b, 0x22, 0x00, 0x24, 0x00}
	code = append(code, call...)
	return append(code, 0x20, 0x00, 0x41, 0x20, 0x6a, 0x24, 0x00, 0x0b)
}

func TestZeroWasmFrames(t *testing.T) {
	bodies := [][]byte{
		frameCode(0x10, 0x00),                               // calls the unwind import
		frameCode(),                                         // leaf
		frameCode(0x41, 0x00, 0x11, 0x00, 0x00),             // indirect call that may reach function 1
		frameCode(0x41, 0x00, 0x41, 0x00, 0x11, 0x01, 0x00), // indirect call with no pausing target
	}
	pausing := []bool{true, false, true, false}

	build := func(bodies [][]byte) []byte {
		var m []byte
		m = append(m, "\x00asm\x01\x00\x00\x00"...)
		m = append(m, wasmSection(1, []byte{2, 0x60, 0, 0, 0x60, 1, 0x7f, 0})...)
		imp := []byte{1, 8}
		imp = append(imp, "asyncify"...)
		imp = append(imp, 12)
		imp = append(imp, "start_unwind"...)
		imp = append(imp, 0, 0)
		m = append(m, wasmSection(2, imp)...)
		m = append(m, wasmSection(3, []byte{4, 0, 0, 0, 0})...)
		m = append(m, wasmSection(4, []byte{1, 0x70, 0, 1})...)
		m = append(m, wasmSection(6, []byte{1, 0x7f, 1, 0x41, 0x80, 0x80, 0x04, 0x0b})...)
		m = append(m, wasmSection(9, []byte{1, 0, 0x41, 0, 0x0b, 1, 1})...) // table[0] = function 1
		code := []byte{byte(len(bodies))}
		for _, b := range bodies {
			code = append(code, wasmBody(b)...)
		}
		return append(m, wasmSection(10, code)...)
	}

	out, err := rewriteWasmFramesBytes(build(bodies), wasmFrameRewrite{zero: true})
	if err != nil {
		t.Fatal(err)
	}
	clr := appendFrameClear(nil, 0, 32, false)
	if len(clr) != 4*7 {
		t.Errorf("clear code is %d bytes, want four i64 stores", len(clr))
	}
	var want [][]byte
	for i, b := range bodies {
		if pausing[i] {
			b = append(b[:framePrologue:framePrologue], append(clr, b[framePrologue:]...)...)
		}
		want = append(want, b)
	}
	if !bytes.Equal(out, build(want)) {
		t.Errorf("rewritten module differs\n got: %x\nwant: %x", out, build(want))
	}
}

func TestWasmStackCheck(t *testing.T) {
	// Function 2 is the overflow handler, global 1 the limit.
	leaf := []byte{0x23, 0x00, 0x41, 0x80, 0x01, 0x6b, 0x21, 0x00, 0x0b}       // 128 byte frame in local 0, SP not stored back
	bare := []byte{0x23, 0x00, 0x41, 0x10, 0x6b, 0x28, 0x02, 0x00, 0x1a, 0x0b} // 16 byte frame used without a local
	bodies := [][]byte{frameCode(0x10, 0x00), {0x00, 0x0b}, leaf, bare}

	build := func(bodies [][]byte, names bool) []byte {
		var m []byte
		m = append(m, "\x00asm\x01\x00\x00\x00"...)
		m = append(m, wasmSection(1, []byte{1, 0x60, 0, 0})...)
		imp := []byte{1, 8}
		imp = append(imp, "asyncify"...)
		imp = append(imp, 12)
		imp = append(imp, "start_unwind"...)
		imp = append(imp, 0, 0)
		m = append(m, wasmSection(2, imp)...)
		m = append(m, wasmSection(3, []byte{4, 0, 0, 0, 0})...)
		m = append(m, wasmSection(6, []byte{2, 0x7f, 1, 0x41, 0x80, 0x80, 0x04, 0x0b, 0x7f, 1, 0x41, 0, 0x0b})...)
		code := []byte{byte(len(bodies))}
		for _, b := range bodies {
			code = append(code, wasmBody(b)...)
		}
		m = append(m, wasmSection(10, code)...)
		if !names {
			return m
		}
		ns := []byte{4}
		ns = append(ns, "name"...)
		fn := append([]byte{1, 2, 21}, "tinygo_stack_overflow"...)
		ns = append(ns, append([]byte{1, byte(len(fn))}, fn...)...)
		gl := append([]byte{1, 1, 18}, "tinygo_stack_limit"...)
		ns = append(ns, append([]byte{7, byte(len(gl))}, gl...)...)
		return append(m, wasmSection(0, ns)...)
	}
	insert := func(b []byte, at int, code ...[]byte) []byte {
		out := append([]byte{}, b[:at]...)
		for _, c := range code {
			out = append(out, c...)
		}
		return append(out, b[at:]...)
	}
	fromLocal := appendStackCheck(nil, wasmAlloc{after: 1, local: 0}, 0, 1, 2)
	if len(fromLocal) != 10 {
		t.Errorf("check from a local is %d bytes, want 10", len(fromLocal))
	}

	out, err := rewriteWasmFramesBytes(build(bodies, true), wasmFrameRewrite{stackCheck: true})
	if err != nil {
		t.Fatal(err)
	}
	want := [][]byte{
		insert(bodies[0], framePrologue, fromLocal),
		bodies[1],
		insert(leaf, 8, fromLocal),
		insert(bare, 0, appendStackCheck(nil, wasmAlloc{size: 16}, 0, 1, 2)),
	}
	if !bytes.Equal(out, build(want, true)) {
		t.Errorf("rewritten module differs\n got: %x\nwant: %x", out, build(want, true))
	}

	// A frame that is also cleared is checked first.
	out, err = rewriteWasmFramesBytes(build(bodies, true), wasmFrameRewrite{stackCheck: true, zero: true})
	if err != nil {
		t.Fatal(err)
	}
	want[0] = insert(bodies[0], framePrologue, fromLocal, appendFrameClear(nil, 0, 32, false))
	if !bytes.Equal(out, build(want, true)) {
		t.Errorf("rewritten module with clearing differs\n got: %x\nwant: %x", out, build(want, true))
	}

	if _, err := rewriteWasmFramesBytes(build(bodies, false), wasmFrameRewrite{stackCheck: true}); err != errWasmStackCheckNames {
		t.Errorf("got %v without the names, want errWasmStackCheckNames", err)
	}
}
