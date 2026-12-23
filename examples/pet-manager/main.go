package main

import (
	"fmt"
	"math"
	"sync"
	"time"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/examples/internal/drawutil"
	"github.com/chuccp/go-view/view"
)

const petSize = 220

type petEntry struct {
	id  int
	ctx *goview.Context
}

// PetService owns the dynamic pet collection. Every pet is an independent
// transparent root Window; the manager never holds another Window directly.
type PetService struct {
	mu      sync.Mutex
	nextID  int
	pets    []petEntry
	manager *goview.Context
	visible bool
	opacity float32
}

func newPetService() *PetService {
	return &PetService{visible: true, opacity: 1}
}

func (s *PetService) BindManager(ctx *goview.Context) {
	s.mu.Lock()
	s.manager = ctx
	s.mu.Unlock()
}

func (s *PetService) managerContext() *goview.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.manager
}

func (s *PetService) BindPet(id int, ctx *goview.Context) {
	s.mu.Lock()
	s.pets = append(s.pets, petEntry{id: id, ctx: ctx})
	visible, opacity := s.visible, s.opacity
	s.mu.Unlock()

	if !visible {
		ctx.GetWindow().Hide()
	}
	ctx.GetWindow().SetOpacity(opacity)
	s.ArrangePets()
}

func (s *PetService) UnbindPet(id int) {
	s.mu.Lock()
	for i, pet := range s.pets {
		if pet.id == id {
			s.pets = append(s.pets[:i], s.pets[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
	s.ArrangePets()
}

func (s *PetService) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pets)
}

func (s *PetService) Visible() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.visible
}

func (s *PetService) petContexts() []*goview.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*goview.Context, 0, len(s.pets))
	for _, pet := range s.pets {
		out = append(out, pet.ctx)
	}
	return out
}

// AddPet creates one more independent transparent root Window.
func (s *PetService) AddPet(source *goview.Context) bool {
	s.mu.Lock()
	s.nextID++
	id := s.nextID
	s.mu.Unlock()

	intent := goview.NewIntent(func() goview.Window { return &PetWindow{} })
	intent.PutInt("petID", id)
	return source.StartRootWindowWithOptions(intent,
		goview.WithTitle(fmt.Sprintf("Pet %d", id)),
		goview.WithSize(petSize, petSize),
		goview.WithTitleBar(goview.TitleBarFrameless),
		goview.WithTransparent(true),
		goview.WithAlwaysOnTop(true),
		goview.WithNoActivate(true),
		goview.WithStateKey(fmt.Sprintf("pet-window-%d", id)),
	)
}

// RemoveLast closes the most recently added pet.
func (s *PetService) RemoveLast() {
	s.mu.Lock()
	if len(s.pets) == 0 {
		s.mu.Unlock()
		return
	}
	last := s.pets[len(s.pets)-1]
	s.pets = s.pets[:len(s.pets)-1]
	s.mu.Unlock()
	last.ctx.Finish()
}

func (s *PetService) SetVisible(visible bool) {
	s.mu.Lock()
	s.visible = visible
	pets := append([]*goview.Context(nil), s.petContextsLocked()...)
	s.mu.Unlock()
	for _, ctx := range pets {
		ctx.GetWindow().SetVisible(visible)
	}
}

func (s *PetService) SetOpacity(opacity float32) {
	s.mu.Lock()
	s.opacity = opacity
	pets := append([]*goview.Context(nil), s.petContextsLocked()...)
	s.mu.Unlock()
	for _, ctx := range pets {
		ctx.GetWindow().SetOpacity(opacity)
	}
}

func (s *PetService) petContextsLocked() []*goview.Context {
	out := make([]*goview.Context, 0, len(s.pets))
	for _, pet := range s.pets {
		out = append(out, pet.ctx)
	}
	return out
}

// ArrangePets lays every pet into columns along the right edge of the primary
// work area, filling top-to-bottom and then moving left. It keeps the left
// side free for the manager window.
func (s *PetService) ArrangePets() {
	ctx := s.managerContext()
	pets := s.petContexts()
	if ctx == nil || len(pets) == 0 {
		return
	}
	screens, ok := ctx.GetAdapter[goview.Screens]()
	if !ok {
		return
	}
	display, ok := screens.Primary()
	if !ok {
		return
	}
	work := display.WorkArea
	const gap = 16
	const margin = 24
	rows := int((work.Bottom - work.Top - 2*margin + gap) / float32(petSize+gap))
	if rows < 1 {
		rows = 1
	}
	for i, petCtx := range pets {
		column := i / rows
		row := i % rows
		x := int(work.Right - margin - float32(petSize) - float32(column*(petSize+gap)))
		y := int(work.Top + margin + float32(row*(petSize+gap)))
		petCtx.GetWindow().SetPosition(x, y)
	}
}

func (s *PetService) ShowManager() {
	ctx := s.managerContext()
	if ctx == nil {
		return
	}
	ctx.GetWindow().Show()
}

// ManagerWindow is the normal application window that owns the pet collection.
type ManagerWindow struct {
	ctx     *goview.Context
	svc     *PetService
	status  *view.TextView
	started bool
}

func (w *ManagerWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	w.svc = ctx.MustGetDependency[*PetService]()
	w.svc.BindManager(ctx)
	ctx.GetWindow().SetPosition(80, 120)

	root := view.NewLinearLayout(ctx, view.Vertical)
	root.Padding(24)
	root.SetGap(10)

	title := view.NewTextView(ctx, "桌面宠物管理器")
	title.SetTextSize(22).SetBold(true)
	root.AddView(title)

	desc := view.NewTextView(ctx, "每只宠物都是独立的透明浮窗；管理器可以不断添加并统一控制它们。")
	desc.SetTextSize(14)
	root.AddView(desc)

	w.status = view.NewTextView(ctx, "宠物数量：0")
	root.AddView(w.status)

	add := view.NewPrimaryButton(ctx, "添加宠物")
	add.OnClick(func(*view.Event) {
		if !w.svc.AddPet(w.ctx) {
			w.status.SetText("添加失败：当前平台不支持透明窗口")
			return
		}
		time.AfterFunc(220*time.Millisecond, w.updateStatus)
	})
	root.AddView(add)

	remove := view.NewButton(ctx, "移除最后一只")
	remove.OnClick(func(*view.Event) {
		w.svc.RemoveLast()
		time.AfterFunc(120*time.Millisecond, w.updateStatus)
	})
	root.AddView(remove)

	show := view.NewButton(ctx, "全部显示")
	show.OnClick(func(*view.Event) {
		w.svc.SetVisible(true)
		w.updateStatus()
	})
	root.AddView(show)

	hide := view.NewButton(ctx, "全部隐藏")
	hide.OnClick(func(*view.Event) {
		w.svc.SetVisible(false)
		w.updateStatus()
	})
	root.AddView(hide)

	arrange := view.NewButton(ctx, "排列宠物")
	arrange.OnClick(func(*view.Event) { w.svc.ArrangePets() })
	root.AddView(arrange)

	opaque := view.NewButton(ctx, "全部不透明")
	opaque.OnClick(func(*view.Event) { w.svc.SetOpacity(1) })
	root.AddView(opaque)

	translucent := view.NewButton(ctx, "全部半透明（70%）")
	translucent.OnClick(func(*view.Event) { w.svc.SetOpacity(0.7) })
	root.AddView(translucent)

	quit := view.NewButton(ctx, "退出应用")
	quit.OnClick(func(*view.Event) { goview.Quit(w.ctx) })
	root.AddView(quit)

	ctx.SetContentView(root)
}

func (w *ManagerWindow) OnActivate() {
	w.updateStatus()
	if w.started {
		return
	}
	w.started = true
	if w.svc.Count() == 0 {
		w.svc.AddPet(w.ctx)
	}
	time.AfterFunc(300*time.Millisecond, w.updateStatus)
}

// OnCloseRequested hides the manager instead of exiting the application, so
// the pets and the tray keep running.
func (w *ManagerWindow) OnCloseRequested() bool {
	w.ctx.GetWindow().Hide()
	return false
}

func (w *ManagerWindow) updateStatus() {
	state := "已显示"
	if !w.svc.Visible() {
		state = "已隐藏"
	}
	w.status.SetText(fmt.Sprintf("宠物数量：%d（%s）", w.svc.Count(), state))
}

// PetWindow is one transparent floating root Window.
type PetWindow struct {
	id  int
	ctx *goview.Context
	svc *PetService
}

func (w *PetWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	w.svc = ctx.MustGetDependency[*PetService]()
	w.id, _ = ctx.Intent().GetInt("petID")
	w.svc.BindPet(w.id, ctx)

	root := view.NewFrameLayout(ctx)
	pet := view.NewImageView(ctx, petImage(w.id))
	pet.SetScaleType(view.ImageScaleCenter)
	pet.SetWindowDrag(true) // drag the body to move this pet
	pet.OnContextMenu(func(*view.Event) {
		w.svc.ShowManager() // right-click opens the manager
	})
	root.AddView(pet, view.LayoutParams{
		Width:   petSize - 20,
		Height:  petSize - 20,
		Gravity: view.GravityCenter,
	})
	ctx.SetContentView(root)
}

func (w *PetWindow) OnDestroy() {
	if w.svc != nil {
		w.svc.UnbindPet(w.id)
	}
}

func petImage(id int) *view.Image {
	const size = petSize - 20
	img := view.NewImage(size, size)
	cx, cy := size/2.0, size/2.0+4
	const radius = 88.0
	// Give every pet a slightly different body color.
	redShift := float64((id*23)%40 - 20)
	greenShift := float64((id*31)%50 - 25)
	blueShift := float64((id*17)%40 - 20)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			coverage := radius + 0.5 - math.Hypot(dx, dy)
			if coverage <= 0 {
				continue
			}
			if coverage > 1 {
				coverage = 1
			}
			t := (dy + radius) / (2 * radius)
			r := drawutil.ClampByte(255 - 40*t + redShift)
			g := drawutil.ClampByte(180 - 60*t + greenShift)
			b := drawutil.ClampByte(90 - 40*t + blueShift)
			img.Set(x, y, view.RGBA(r, g, b, float32(coverage)))
		}
	}
	drawutil.BlendCircle(img, cx-30, cy-20, 13, view.RGB(255, 255, 255))
	drawutil.BlendCircle(img, cx+30, cy-20, 13, view.RGB(255, 255, 255))
	drawutil.BlendCircle(img, cx-26, cy-18, 6.5, view.RGB(40, 40, 50))
	drawutil.BlendCircle(img, cx+34, cy-18, 6.5, view.RGB(40, 40, 50))
	drawutil.BlendCircle(img, cx-27, cy-22, 2.2, view.RGB(255, 255, 255))
	drawutil.BlendCircle(img, cx+33, cy-22, 2.2, view.RGB(255, 255, 255))
	drawutil.BlendCircle(img, cx-42, cy+20, 9, view.RGBA(255, 120, 120, 0.55))
	drawutil.BlendCircle(img, cx+42, cy+20, 9, view.RGBA(255, 120, 120, 0.55))
	return img
}

func main() {
	service := newPetService()
	tray := &goview.Tray{
		Tooltip: "Pet Manager",
		Items: []goview.MenuItem{
			{Label: "打开管理器", Action: func(ctx *goview.Context) {
				ctx.MustGetDependency[*PetService]().ShowManager()
			}},
			{Label: "添加宠物", Action: func(ctx *goview.Context) {
				ctx.MustGetDependency[*PetService]().AddPet(ctx)
			}},
			{Label: "全部显示", Action: func(ctx *goview.Context) {
				ctx.MustGetDependency[*PetService]().SetVisible(true)
			}},
			{Label: "全部隐藏", Action: func(ctx *goview.Context) {
				ctx.MustGetDependency[*PetService]().SetVisible(false)
			}},
			goview.MenuSeparator(),
			{Label: "退出", Action: func(ctx *goview.Context) { goview.Quit(ctx) }},
		},
	}
	err := goview.New(
		goview.WithTitle("Pet Manager"),
		goview.WithSize(560, 520),
		goview.WithDependency(service),
		goview.WithTray(tray),
		goview.WithRootWindow(func() goview.Window { return &ManagerWindow{} }),
	).Run()
	if err != nil {
		panic(err)
	}
}
