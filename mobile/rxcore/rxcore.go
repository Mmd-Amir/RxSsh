// Package rxcore is the bridge between the Android app and the RX SSH core.
// It is compiled with `gomobile bind` into an Android library (.aar).
//
// gomobile only passes simple types, so the whole API is three calls:
//
//	Start(dataDir, vaultKey, listener)  start the core once per process
//	Call(service, method, argsJSON)     call any binding method by name
//	Stop()                              shut down
//
// Call reuses exactly the binding methods the Windows app exposes to its
// frontend (Servers, Terminal, Files, Transfers, Archive, ...), so both apps
// share one tested implementation. Arguments are a JSON array; the reply is
// {"ok":true,"result":...} or {"ok":false,"error":"<wire error JSON>"}.
// Backend events (terminal output, transfer and archive progress, prompts)
// arrive through Listener.OnEvent(name, payloadJSON).
package rxcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"runtime/debug"
	"sync"

	"rxssh/internal/app"
	"rxssh/internal/config"
	"rxssh/internal/core"
	"rxssh/internal/errs"
	"rxssh/internal/vault"
)

// Listener receives backend events. Implemented in Kotlin.
type Listener interface {
	OnEvent(name string, payload string)
}

var (
	mu       sync.RWMutex
	c        *core.Core
	services map[string]reflect.Value
)

var errorType = reflect.TypeOf((*error)(nil)).Elem()

// appAllowed lists the App methods that make sense without a desktop window
// (the others open native Windows dialogs or control the tray).
var appAllowed = map[string]bool{
	"GetBootstrap": true, "SaveSettings": true, "ResetSettings": true, "ResolvePrompt": true,
	"NetStats": true, "SetWeakMode": true, "ActiveTransfers": true, "LogsTail": true, "LogsClear": true,
}

// Start initialises the core. dataDir is the app's private files folder;
// vaultKey is the 32-byte key that seals saved passwords and keys (the app
// keeps it wrapped by the Android Keystore). Safe to call more than once.
func Start(dataDir string, vaultKey []byte, l Listener) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("core start panicked: %v", r)
		}
	}()
	mu.Lock()
	defer mu.Unlock()
	if c != nil {
		return nil
	}
	if l == nil {
		return errors.New("listener is required")
	}
	if err := vault.SetKey(vaultKey); err != nil {
		return err
	}
	config.SetRoot(dataDir)
	cc, err := core.New()
	if err != nil {
		return err
	}
	cc.Bus.SetSink(func(name string, data []any) {
		var payload any
		switch len(data) {
		case 0:
		case 1:
			payload = data[0]
		default:
			payload = data
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return
		}
		l.OnEvent(name, string(b))
	})
	cc.Startup(context.Background())
	c = cc
	services = map[string]reflect.Value{
		"App":       reflect.ValueOf(app.NewApp(cc, nil)),
		"Cloud":     reflect.ValueOf(app.NewCloud(cc)),
		"Servers":   reflect.ValueOf(app.NewServers(cc)),
		"Terminal":  reflect.ValueOf(app.NewTerminal(cc)),
		"Files":     reflect.ValueOf(app.NewFiles(cc)),
		"Transfers": reflect.ValueOf(app.NewTransfers(cc)),
		"Archive":   reflect.ValueOf(app.NewArchive(cc)),
		"Editor":    reflect.ValueOf(app.NewEditor(cc)),
		"Commands":  reflect.ValueOf(app.NewCommands(cc)),
		"Monitor":   reflect.ValueOf(app.NewMonitor(cc)),
		"Services":  reflect.ValueOf(app.NewServices(cc)),
		"Tunnels":   reflect.ValueOf(app.NewTunnels(cc)),
	}
	return nil
}

// Stop shuts the core down (connections, transfers, database).
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if c == nil {
		return
	}
	c.Shutdown()
	c = nil
	services = nil
}

// Version returns the core version.
func Version() string { return config.Version }

type reply struct {
	OK     bool   `json:"ok"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

func fail(err error) string {
	b, _ := json.Marshal(reply{Error: errs.Wire(err).Error()})
	return string(b)
}

// Call invokes service.method with a JSON array of arguments.
func Call(service, method, argsJSON string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = fail(errs.New(errs.CodeInternal, fmt.Sprintf("panic in %s.%s: %v\n%s", service, method, r, debug.Stack())))
		}
	}()
	if service == "App" && !appAllowed[method] {
		return fail(errs.New(errs.CodeUnsupported, "App."+method+" is desktop-only"))
	}
	mu.RLock()
	sv, ok := services[service]
	mu.RUnlock()
	if !ok {
		return fail(errs.New(errs.CodeNotConnected, "core not started or unknown service: "+service))
	}
	m := sv.MethodByName(method)
	if !m.IsValid() {
		return fail(errs.New(errs.CodeInvalid, "unknown method: "+service+"."+method))
	}
	t := m.Type()
	var raw []json.RawMessage
	if argsJSON != "" {
		if err := json.Unmarshal([]byte(argsJSON), &raw); err != nil {
			return fail(errs.Wrap(errs.CodeInvalid, err))
		}
	}
	if len(raw) != t.NumIn() {
		return fail(errs.New(errs.CodeInvalid, fmt.Sprintf("%s.%s takes %d argument(s), got %d", service, method, t.NumIn(), len(raw))))
	}
	in := make([]reflect.Value, t.NumIn())
	for i := range in {
		v := reflect.New(t.In(i))
		if err := json.Unmarshal(raw[i], v.Interface()); err != nil {
			return fail(errs.Wrap(errs.CodeInvalid, fmt.Errorf("argument %d: %w", i+1, err)))
		}
		in[i] = v.Elem()
	}
	var result any
	for _, o := range m.Call(in) {
		if o.Type().Implements(errorType) && o.Type().Kind() == reflect.Interface {
			if !o.IsNil() {
				// Bindings already return wire-encoded errors; keep their text.
				b, _ := json.Marshal(reply{Error: o.Interface().(error).Error()})
				return string(b)
			}
			continue
		}
		result = o.Interface()
	}
	b, err := json.Marshal(reply{OK: true, Result: result})
	if err != nil {
		return fail(err)
	}
	return string(b)
}
