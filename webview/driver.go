package webview

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Controller adds request/response JavaScript evaluation to a WebView2 view.
// It is intended for model-driven game operation: Observe reads a bounded DOM
// snapshot, while Click/TypeText/PressKey perform one controlled action.
type Controller struct {
	WebView
	mu      sync.Mutex
	pending map[string]chan bridgeReply
	seq     uint64
}

type bridgeReply struct {
	OK    bool   `json:"ok"`
	Value string `json:"value"`
	Error string `json:"error"`
}

// NewController creates a WebView2 view and installs the internal JS bridge.
// The bridge is installed before any game page is loaded.
func NewController(options WebViewOptions) (*Controller, error) {
	view := NewWithOptions(options)
	if view == nil {
		return nil, fmt.Errorf("webview: WebView2 runtime is unavailable")
	}
	c := &Controller{WebView: view, pending: make(map[string]chan bridgeReply)}
	if err := view.Bind("__goViewBridge", c.receive); err != nil {
		view.Destroy()
		return nil, fmt.Errorf("webview: install JS bridge: %w", err)
	}
	return c, nil
}

func (c *Controller) receive(message string) {
	var envelope struct {
		ID string `json:"id"`
		bridgeReply
	}
	if json.Unmarshal([]byte(message), &envelope) != nil {
		return
	}
	c.mu.Lock()
	ch := c.pending[envelope.ID]
	delete(c.pending, envelope.ID)
	c.mu.Unlock()
	if ch != nil {
		ch <- envelope.bridgeReply
	}
}

// Evaluate executes one JavaScript expression and waits for its JSON-safe
// result. Promises are awaited by the page-side bridge.
func (c *Controller) Evaluate(ctx context.Context, expression string) (string, error) {
	c.mu.Lock()
	c.seq++
	id := fmt.Sprintf("gv-%d", c.seq)
	ch := make(chan bridgeReply, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	remove := func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}
	defer remove()
	idJSON, _ := json.Marshal(id)
	exprJSON, _ := json.Marshal(expression)
	script := `(function(){var id=` + string(idJSON) + `;var expr=` + string(exprJSON) + `;Promise.resolve().then(function(){return (0,eval)(expr)}).then(function(v){var s;try{s=JSON.stringify(v===undefined?null:v)}catch(e){s=JSON.stringify(String(v))}window.__goViewBridge(JSON.stringify({id:id,ok:true,value:s===undefined?"null":s}))}).catch(function(e){window.__goViewBridge(JSON.stringify({id:id,ok:false,error:String(e&&e.stack||e)}))})})()`
	// WebView2 scripting must be issued on the UI/message-loop thread.
	c.WebView.Dispatch(func() { c.WebView.Eval(script) })
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case reply := <-ch:
		if !reply.OK {
			return "", fmt.Errorf("webview JS: %s", reply.Error)
		}
		return reply.Value, nil
	}
}

// Observation is the bounded page state sent to the game-playing model.
type Observation struct {
	URL    string            `json:"url"`
	Title  string            `json:"title"`
	Text   string            `json:"text"`
	Focus  string            `json:"focus"`
	Screen string            `json:"screen,omitempty"`
	Items  []ObservationItem `json:"items"`
}

type ObservationItem struct {
	ID       string `json:"id"`
	Tag      string `json:"tag"`
	Text     string `json:"text"`
	Role     string `json:"role,omitempty"`
	TestID   string `json:"testId,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

const observeScript = `(function(){
var active=document.querySelector('.screen.active');var root=active||document.body;
var nodes=Array.from(root.querySelectorAll('button,a,input,select,textarea,[role=button],[onclick],[tabindex]')).filter(function(el){var r=el.getBoundingClientRect();return r.width>0&&r.height>0}).slice(0,120);
var items=nodes.map(function(el,i){var key='gv-'+(i+1);el.setAttribute('data-goview-id',key);return {id:key,tag:el.tagName.toLowerCase(),text:((el.innerText||el.getAttribute('aria-label')||el.value||el.getAttribute('placeholder')||'')+'').trim().slice(0,160),role:el.getAttribute('role')||'',testId:el.getAttribute('data-testid')||'',disabled:!!el.disabled}});
return {url:location.href,title:document.title,text:((active?active.textContent:((root&&root.innerText)||''))||'').slice(0,12000),focus:document.activeElement?document.activeElement.tagName.toLowerCase():'',screen:active?String(active.getAttribute('data-state')||active.className||''):'',items:items};})()`

func (c *Controller) Observe(ctx context.Context) (Observation, error) {
	raw, err := c.Evaluate(ctx, observeScript)
	if err != nil {
		return Observation{}, err
	}
	var obs Observation
	if err := json.Unmarshal([]byte(raw), &obs); err != nil {
		return Observation{}, fmt.Errorf("webview: decode observation: %w", err)
	}
	return obs, nil
}

func (c *Controller) Click(ctx context.Context, id string) error {
	idJSON, _ := json.Marshal(id)
	expr := `(function(){var el=document.querySelector('[data-goview-id='+JSON.stringify(` + string(idJSON) + `)+']');if(!el)throw new Error('element not found');if(el.disabled)throw new Error('element disabled');el.click();return true})()`
	_, err := c.Evaluate(ctx, expr)
	return err
}

func (c *Controller) TypeText(ctx context.Context, id, text string) error {
	idJSON, _ := json.Marshal(id)
	textJSON, _ := json.Marshal(text)
	expr := `(function(){var el=document.querySelector('[data-goview-id='+JSON.stringify(` + string(idJSON) + `)+']');if(!el)throw new Error('element not found');el.focus();var proto=el.tagName==='TEXTAREA'?HTMLTextAreaElement.prototype:HTMLInputElement.prototype;var setter=Object.getOwnPropertyDescriptor(proto,'value');if(setter&&setter.set)setter.set.call(el,` + string(textJSON) + `);else el.value=` + string(textJSON) + `;el.dispatchEvent(new Event('input',{bubbles:true}));el.dispatchEvent(new Event('change',{bubbles:true}));return true})()`
	_, err := c.Evaluate(ctx, expr)
	return err
}

func (c *Controller) PressKey(ctx context.Context, key string) error {
	keyJSON, _ := json.Marshal(key)
	expr := `(function(){var key=` + string(keyJSON) + `;var map={Enter:13,Escape:27,Space:32,Backspace:8,Tab:9,ArrowLeft:37,ArrowUp:38,ArrowRight:39,ArrowDown:40};var code=map[key]|| (key.length===1?key.toUpperCase().charCodeAt(0):0);var el=document.activeElement||document.body;['keydown','keyup'].forEach(function(type){el.dispatchEvent(new KeyboardEvent(type,{key:key,code:key,keyCode:code,which:code,bubbles:true,cancelable:true}))});return true})()`
	_, err := c.Evaluate(ctx, expr)
	return err
}

// SendAppMessage directly invokes the game's handlePhoneData JavaScript
// function with an Interactive-content payload, exactly as the TV template
// expects when a phone APP message arrives. Calling the handler directly also
// works for TV pages that listen locally rather than through an iframe parent.
// Only bounded event names validated by gameplay are accepted; voice is never
// synthesized.
func (c *Controller) SendAppMessage(ctx context.Context, event string) error {
	switch event {
	case "appReady", "appStart", "parentConfirm", "retry", "closeResult", "timeout", "gameRestart":
	default:
		return fmt.Errorf("webview: unsupported simulated app event %q", event)
	}
	payload, _ := json.Marshal(map[string]any{"msgType": "Interactive", "content": map[string]any{"type": event}})
	expr := `(function(){var payload=` + string(payload) + `;if(typeof handlePhoneData!=='function')throw new Error('game page has no handlePhoneData function');handlePhoneData(payload);return true})()`
	_, err := c.Evaluate(ctx, expr)
	return err
}

// SendGameConfig posts the database-stored game config into the page using
// TV's standard QUIZ_DATA message. Templates use it to render their real
// title, prompts, questions, params and assets instead of fallback content.
func (c *Controller) SendGameConfig(ctx context.Context, configJSON string) error {
	trimmed := strings.TrimSpace(configJSON)
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		return fmt.Errorf("webview: invalid game config JSON")
	}
	expr := `(function(){var cfg=` + trimmed + `;window.postMessage({action:'QUIZ_DATA',data:{interactConfig:cfg}},'*');return true})()`
	_, err := c.Evaluate(ctx, expr)
	return err
}

// Wait polls a JS expression until it returns truthy.
func (c *Controller) Wait(ctx context.Context, expression string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		raw, err := c.Evaluate(ctx, expression)
		if err == nil && strings.TrimSpace(raw) != "false" && strings.TrimSpace(raw) != "null" && strings.TrimSpace(raw) != "0" {
			return nil
		}
		if err != nil && ctx.Err() != nil {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("webview: wait timeout")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(120 * time.Millisecond):
		}
	}
}
