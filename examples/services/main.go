package main

import (
	"fmt"
	"log"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/view"
)

type Store struct {
	Count int
}

type Greeting struct {
	Prefix string
}

type WorkerService struct {
	goview.WorkerBase
	runs int
}

func (s *WorkerService) OnStart(_ *goview.Intent) {
	s.runs++
}

type App struct {
	goview.ApplicationBase
	Store *Store `inject:""`
}

func (a *App) ProvideDependencies(services *goview.DependencyRegistry) {
	prefix := "Hello"
	if a.Store != nil {
		prefix = fmt.Sprintf("Hello (%d registrations)", a.Store.Count)
	}
	_ = services.Inject(&Greeting{Prefix: prefix})
}

type MainWindow struct {
	Store    *Store    `inject:""`
	Greeting *Greeting `inject:""`
	Worker   *WorkerService
	label    *view.TextView
}

func (w *MainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.Worker, _ = ctx.GetDependency[*WorkerService]()
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.SetGap(12)
	root.Padding(24)

	title := view.NewTextView(ctx, "Application Dependencies")
	title.SetTextSize(22).SetBold(true)
	root.AddView(title)

	w.label = view.NewTextView(ctx, w.Greeting.Prefix)
	w.label.SetGravity(view.GravityCenter)
	root.AddView(w.label)

	button := view.NewPrimaryButton(ctx, "Use injected service")
	button.OnClick(func(*view.Event) {
		w.Store.Count++
		store, _ := ctx.GetDependency[*Store]()
		goview.StartWorker(ctx, w.Worker, goview.NewIntent(nil).PutString("source", "button"))
		w.label.SetText(fmt.Sprintf(
			"%s · count=%d · worker runs=%d",
			w.Greeting.Prefix,
			store.Count,
			w.Worker.runs,
		))
	})
	root.AddView(button)
	ctx.SetContentView(root)
}

func main() {
	store := &Store{Count: 1}
	worker := &WorkerService{}
	err := goview.New(
		goview.WithTitle("go-view services"),
		goview.WithSize(480, 300),
		goview.WithDependency(store),
		goview.WithDependency(worker),
		goview.WithLaunchWorker(func() *WorkerService { return worker }),
		goview.WithApplication(func() goview.Application { return &App{} }),
		goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
}
