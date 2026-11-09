// Package ui contains RepoClima's native, online-only Go desktop interface.
package ui

import (
	"context"
	"fmt"
	"image/color"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/TrabalhoClimaLP/RepoClima/internal/config"
	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
	"github.com/TrabalhoClimaLP/RepoClima/internal/geocoding"
	"github.com/TrabalhoClimaLP/RepoClima/internal/incidents"
	"github.com/TrabalhoClimaLP/RepoClima/internal/journey"
	"github.com/TrabalhoClimaLP/RepoClima/internal/maptiles"
	"github.com/TrabalhoClimaLP/RepoClima/internal/routing"
	"github.com/TrabalhoClimaLP/RepoClima/internal/utils"
	"github.com/TrabalhoClimaLP/RepoClima/internal/weather"
)

type Options struct {
	DataDir, CacheDir string
	Ready             func(fyne.Window)
}

type application struct {
	overlay                                                                                     *fyne.Container
	window                                                                                      fyne.Window
	store                                                                                       *incidents.Store
	mapView                                                                                     *Map
	geocoder                                                                                    *geocoding.Client
	weather                                                                                     *weather.Client
	areas                                                                                       *weather.AreaClient
	ctx                                                                                         context.Context
	request, searchRequest, areaRequest                                                         uint64
	cancel, searchCancel, areaCancel                                                            context.CancelFunc
	areaTimer                                                                                   *time.Timer
	nextArea                                                                                    time.Time
	selected                                                                                    domain.Coordinate
	chosen                                                                                      [2]*domain.Place
	last                                                                                        *domain.Journey
	origin, destination                                                                         *widget.Entry
	status, detail, duration, distance, tripWeather, weatherCondition, weatherMeta, weatherTime *widget.Label
	temperature                                                                                 *canvas.Text
	planButton                                                                                  *widget.Button
	results                                                                                     []domain.Place
	searchTarget                                                                                int
	resultList                                                                                  *widget.List
	resultBox, selectionBox                                                                     *fyne.Container
	resultCaption                                                                               *widget.Label
	progress                                                                                    *widget.ProgressBarInfinite
	selectionLabel                                                                              *widget.Label
	onReady                                                                                     func(fyne.Window)
	routeReady, areaReady                                                                       bool
}

func Run(options Options) error {
	store, err := incidents.Open(filepath.Join(options.DataDir, "incidents.json"))
	if err != nil {
		return err
	}
	a := app.NewWithID("br.edu.repoclima.desktop")
	if err := lang.AddTranslationsForLocale([]byte(`{"(Select one)":"Selecione"}`), fyne.Locale("pt-BR")); err != nil {
		return err
	}
	a.Settings().SetTheme(appTheme{})
	window := a.NewWindow("RepoClima · Veja o tempo antes de sair")
	window.Resize(fyne.NewSize(1280, 820))
	ctx, stop := context.WithCancel(context.Background())
	client := &http.Client{Timeout: 15 * time.Second}
	weatherClient := &weather.Client{BaseURL: config.EnvOr("REPOCLIMA_WEATHER_URL", "https://api.open-meteo.com"), HTTP: client}
	var tiles *maptiles.Cache
	if template := config.EnvOr("REPOCLIMA_TILE_URL", ""); template != "" {
		tiles = maptiles.New(options.CacheDir, template)
	} else {
		tiles = maptiles.NewVector(options.CacheDir, config.EnvOr("REPOCLIMA_VECTOR_URL", "https://tiles.openfreemap.org/planet"))
	}
	places := config.BrasiliaPlaces()
	u := &application{window: window, store: store, ctx: ctx, weather: weatherClient, areas: &weather.AreaClient{Client: weatherClient}, onReady: options.Ready,
		geocoder: &geocoding.Client{BaseURL: config.EnvOr("REPOCLIMA_GEOCODING_URL", "https://nominatim.openstreetmap.org"), HTTP: client}, selected: places[0].Position}
	u.mapView = NewMap(tiles, places[0].Position)
	u.build(places)
	u.mapView.OnViewChanged = u.scheduleArea
	window.SetOnClosed(func() {
		stop()
		u.request++
		u.searchRequest++
		u.areaRequest++
		if u.cancel != nil {
			u.cancel()
		}
		if u.searchCancel != nil {
			u.searchCancel()
		}
		if u.areaCancel != nil {
			u.areaCancel()
		}
		if u.areaTimer != nil {
			u.areaTimer.Stop()
		}
		tiles.Close()
	})
	window.Show()
	u.plan()
	u.scheduleArea()
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				fyne.Do(func() {
					if ctx.Err() != nil {
						return
					}
					if u.last != nil {
						u.last.Incidents = journey.Nearby(u.last.Incidents, u.last.Route, time.Now())
					}
					u.scheduleArea()
				})
			}
		}
	}()
	a.Run()
	return nil
}

func wrapped(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	return l
}
func heading(text string) *widget.Label {
	return widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}
func compact(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Truncation = fyne.TextTruncateEllipsis
	return l
}
func panel(content fyne.CanvasObject) *fyne.Container {
	background := canvas.NewRectangle(color.White)
	background.CornerRadius = 20
	background.Shadow = canvas.Shadow{Color: color.NRGBA{R: 28, G: 62, B: 78, A: 25}, BlurRadius: 20, Offset: fyne.NewPos(0, 5)}
	return container.NewStack(background, container.New(layout.NewCustomPaddedLayout(16, 16, 16, 16), content))
}
func link(label, address string) *widget.Hyperlink {
	target, _ := url.Parse(address)
	return widget.NewHyperlink(label, target)
}

func (u *application) build(places []domain.Place) {
	u.chosen = [2]*domain.Place{&places[0], &places[2]}
	u.origin, u.destination = widget.NewEntry(), widget.NewEntry()
	u.origin.SetText(places[0].Name)
	u.destination.SetText(places[2].Name)
	u.origin.SetPlaceHolder("Seu ponto de partida")
	u.destination.SetPlaceHolder("Buscar endereço ou lugar")
	u.status = wrapped("Escolha um lugar e veja o clima no caminho.")
	u.detail = compact("Explore o mapa para ver o tempo na região.")
	u.duration, u.distance = heading("—"), widget.NewLabel("—")
	u.tripWeather = wrapped("Consultando o trajeto…")
	u.temperature = canvas.NewText("—°", color.NRGBA{R: 36, G: 66, B: 83, A: 255})
	u.temperature.TextSize = 43
	u.temperature.TextStyle = fyne.TextStyle{Bold: true}
	u.weatherCondition = heading("Buscando o tempo…")
	u.weatherMeta = compact("Vento e precipitação")
	u.weatherTime = compact("Condições atuais da região")
	u.progress = widget.NewProgressBarInfinite()
	u.progress.Hide()
	u.planButton = widget.NewButtonWithIcon("Ver trajeto", theme.NavigateNextIcon(), u.plan)
	u.planButton.Importance = widget.HighImportance
	u.resultCaption = wrapped("")
	u.resultList = widget.NewList(func() int { return len(u.results) }, func() fyne.CanvasObject { return container.NewVBox(heading("Local"), compact("Endereço")) }, func(id widget.ListItemID, obj fyne.CanvasObject) {
		box := obj.(*fyne.Container)
		box.Objects[0].(*widget.Label).SetText(u.results[id].Name)
		box.Objects[1].(*widget.Label).SetText(u.results[id].Address)
	})
	u.resultList.OnSelected = func(id widget.ListItemID) {
		if id >= 0 && id < len(u.results) {
			place := u.results[id]
			u.choose(u.searchTarget, place)
		}
	}
	u.resultBox = container.NewVBox(u.resultCaption, container.NewGridWrap(fyne.NewSize(328, 180), u.resultList))
	u.resultBox.Hide()
	u.relayout()
	for target, entry := range []*widget.Entry{u.origin, u.destination} {
		target := target
		entry.OnSubmitted = func(string) { u.search(target) }
		entry.OnChanged = func(string) {
			u.chosen[target] = nil
			u.request++
			if u.cancel != nil {
				u.cancel()
			}
			u.planButton.Enable()
			u.progress.Stop()
			u.progress.Hide()
			u.last = nil
			u.mapView.SetJourney(domain.Journey{})
			u.duration.SetText("—")
			u.distance.SetText("")
			u.tripWeather.SetText("Escolha os locais para ver o clima no caminho.")
			u.status.SetText("Pressione Enter ou a lupa para buscar o local.")
			u.searchRequest++
			if u.searchCancel != nil {
				u.searchCancel()
			}
			u.resultBox.Hide()
			u.relayout()
		}
	}
	field := func(title string, entry *widget.Entry, target int) *fyne.Container {
		return container.NewVBox(heading(title), container.NewBorder(nil, nil, nil, widget.NewButtonWithIcon("", theme.SearchIcon(), func() { u.search(target) }), entry))
	}
	searchTitle := canvas.NewText("Para onde vamos?", color.NRGBA{R: 37, G: 65, B: 81, A: 255})
	searchTitle.TextSize = 24
	searchTitle.TextStyle = fyne.TextStyle{Bold: true}
	u.selectionLabel = compact("Ponto escolhido no mapa")
	u.selectionBox = container.NewVBox(widget.NewSeparator(), u.selectionLabel, container.NewGridWithColumns(2, widget.NewButton("Sair daqui", func() { u.choose(0, domain.Place{Name: "Ponto escolhido no mapa", Position: u.selected}) }), widget.NewButton("Ir para cá", func() { u.choose(1, domain.Place{Name: "Ponto escolhido no mapa", Position: u.selected}) })))
	u.selectionBox.Hide()
	u.relayout()
	swap := widget.NewButtonWithIcon("Inverter caminho", theme.ContentRedoIcon(), func() {
		a, b := u.chosen[0], u.chosen[1]
		if a == nil || b == nil {
			return
		}
		u.origin.SetText(b.Name)
		u.destination.SetText(a.Name)
		u.chosen = [2]*domain.Place{b, a}
		u.plan()
	})
	swap.Importance = widget.LowImportance
	searchContent := container.NewVBox(searchTitle, wrapped("Busque um lugar, endereço ou cidade."), field("De onde você sai", u.origin, 0), field("Onde quer chegar", u.destination, 1), u.resultBox, container.NewBorder(nil, nil, nil, swap, u.planButton), u.progress, u.status, u.selectionBox)
	searchCard := panel(container.NewVScroll(searchContent))
	controls := panel(container.NewVBox(widget.NewButtonWithIcon("", theme.ContentAddIcon(), func() { u.mapView.Zoom(1) }), widget.NewButtonWithIcon("", theme.ContentRemoveIcon(), func() { u.mapView.Zoom(-1) }), widget.NewButtonWithIcon("", theme.ZoomFitIcon(), u.mapView.Fit)))
	layerToggle := widget.NewCheck("Clima no mapa", u.mapView.SetWeatherVisible)
	layerToggle.SetChecked(true)
	refreshWeather := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() { u.nextArea = time.Time{}; u.scheduleArea() })
	refreshWeather.Importance = widget.LowImportance
	weatherHeader := container.NewBorder(nil, nil, nil, refreshWeather, compact("AGORA NA REGIÃO"))
	weatherCard := panel(container.NewVBox(weatherHeader, u.temperature, u.weatherCondition, u.weatherMeta, u.weatherTime, layerToggle))
	legend := panel(container.NewVBox(heading("O tempo pelo caminho"), container.NewGridWithColumns(2, swatch(color.NRGBA{R: 246, G: 195, B: 75, A: 255}, "Aberto"), swatch(color.NRGBA{R: 163, G: 183, B: 203, A: 255}, "Nuvens"), swatch(color.NRGBA{R: 71, G: 160, B: 220, A: 255}, "Chuva"), swatch(color.NRGBA{R: 137, G: 115, B: 201, A: 255}, "Trovoadas")), compact("Camada estimada · Open-Meteo")))
	routeButtons := container.NewHBox(widget.NewButton("Ocorrências", u.showIncidents), widget.NewButtonWithIcon("Relatar", theme.ContentAddIcon(), u.addIncident))
	routeCard := panel(container.NewVBox(container.NewBorder(nil, nil, container.NewHBox(u.duration, u.distance), routeButtons), u.tripWeather, u.detail))
	mapContent := container.New(&mapOverlayLayout{searchContent: searchContent}, u.mapView, searchCard, controls, weatherCard, legend, routeCard)
	u.overlay = mapContent
	title := canvas.NewText("RepoClima", routeColor)
	title.TextSize = 25
	title.TextStyle = fyne.TextStyle{Bold: true}
	tagline := widget.NewLabel("Veja o tempo antes de sair.")
	about := widget.NewButtonWithIcon("Sobre o clima", theme.InfoIcon(), func() {
		dialog.ShowInformation("Clima no mapa", "As áreas coloridas e os símbolos mostram condições atuais do modelo Open-Meteo, consultadas para a região visível. As transições são uma aproximação entre células do modelo, não um radar de chuva.\n\nA rota é calculada pelo OSRM, sem congestionamento em tempo real. Ocorrências são relatos locais.", u.window)
	})
	about.Importance = widget.LowImportance
	header := container.NewPadded(container.NewBorder(nil, nil, container.NewHBox(title, tagline), about))
	credits := container.NewHBox(layout.NewSpacer(), link("OpenStreetMap", "https://www.openstreetmap.org/copyright"), link("OpenMapTiles", "https://openmaptiles.org/"), link("OpenFreeMap", "https://openfreemap.org/"), link("Open-Meteo", "https://open-meteo.com/"))
	u.window.SetContent(container.NewBorder(header, credits, nil, nil, mapContent))
	u.mapView.OnPick = func(c domain.Coordinate) {
		u.selected = c
		u.selectionLabel.SetText("Ponto escolhido no mapa")
		u.selectionBox.Show()
		u.relayout()
	}
	u.mapView.OnInspect = func(text string) { u.detail.SetText(text) }
}

func swatch(shade color.Color, label string) *fyne.Container {
	dot := canvas.NewRectangle(shade)
	dot.CornerRadius = 4
	return container.NewHBox(container.NewGridWrap(fyne.NewSize(12, 12), dot), widget.NewLabel(label))
}

type mapOverlayLayout struct{ searchContent fyne.CanvasObject }

func (*mapOverlayLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(1120, 670) }
func (l *mapOverlayLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	objects[0].Move(fyne.NewPos(0, 0))
	objects[0].Resize(size)
	place := func(i int, x, y, w, h float32) {
		objects[i].Move(fyne.NewPos(x, y))
		objects[i].Resize(fyne.NewSize(w, h))
	}
	legendHeight := objects[4].MinSize().Height
	searchHeight := objects[1].MinSize().Height
	if l.searchContent != nil {
		searchHeight = l.searchContent.MinSize().Height + 32
	}
	place(1, 20, 20, 360, min(searchHeight, size.Height-legendHeight-60))
	place(2, size.Width-80, 20, 60, objects[2].MinSize().Height)
	place(3, size.Width-355, 20, 255, objects[3].MinSize().Height)
	routeHeight := objects[5].MinSize().Height
	place(4, 20, size.Height-legendHeight-20, 360, legendHeight)
	place(5, 400, size.Height-routeHeight-20, size.Width-500, routeHeight)
}

func (u *application) relayout() {
	if u.overlay != nil {
		u.overlay.Refresh()
	}
}

func (u *application) choose(target int, place domain.Place) {
	entry := u.origin
	if target == 1 {
		entry = u.destination
	}
	entry.SetText(place.Name)
	u.chosen[target] = &place
	u.resultBox.Hide()
	u.relayout()
	u.selectionBox.Hide()
	u.relayout()
	u.mapView.Focus(place.Position)
	if u.chosen[0] != nil && u.chosen[1] != nil {
		u.plan()
	} else {
		u.status.SetText("Local escolhido. Defina o outro ponto do trajeto.")
	}
}

func (u *application) search(target int) {
	entry := u.origin
	if target == 1 {
		entry = u.destination
	}
	query := strings.TrimSpace(entry.Text)
	if len([]rune(query)) < 3 {
		u.status.SetText("Digite pelo menos 3 letras para buscar.")
		return
	}
	if u.searchCancel != nil {
		u.searchCancel()
	}
	u.searchRequest++
	version := u.searchRequest
	u.searchTarget = target
	ctx, cancel := context.WithTimeout(u.ctx, 18*time.Second)
	u.searchCancel = cancel
	u.results = nil
	u.resultList.UnselectAll()
	u.resultList.Refresh()
	u.resultCaption.SetText("Buscando lugares…")
	u.resultBox.Show()
	u.relayout()
	center := u.mapView.Center()
	go func() {
		defer cancel()
		places, err := u.geocoder.Search(ctx, query, center)
		fyne.Do(func() {
			if u.ctx.Err() != nil || version != u.searchRequest {
				return
			}
			if err != nil {
				u.resultCaption.SetText("Não foi possível buscar. Verifique a conexão e tente novamente.")
				return
			}
			u.results = places
			u.resultList.Refresh()
			if len(places) == 0 {
				u.resultCaption.SetText("Nenhum resultado. Inclua o bairro ou a cidade.")
			} else {
				u.resultCaption.SetText("Escolha o local nos resultados:")
			}
		})
	}()
}

func (u *application) service() journey.Service {
	return journey.Service{Router: &routing.Client{BaseURL: config.EnvOr("REPOCLIMA_ROUTING_URL", "https://router.project-osrm.org"), HTTP: &http.Client{Timeout: 15 * time.Second}}, Weather: u.weather}
}

func (u *application) plan() {
	if u.chosen[0] == nil || u.chosen[1] == nil {
		u.status.SetText("Busque e escolha a origem e o destino antes de traçar o caminho.")
		return
	}
	from, to := u.chosen[0].Position, u.chosen[1].Position
	if u.cancel != nil {
		u.cancel()
	}
	u.request++
	version := u.request
	ctx, cancel := context.WithTimeout(u.ctx, 45*time.Second)
	u.cancel = cancel
	u.planButton.Disable()
	u.progress.Show()
	u.progress.Start()
	u.status.SetText("Traçando seu caminho…")
	service := u.service()
	items := u.store.List(time.Now())
	go func() {
		defer cancel()
		result, err := service.Plan(ctx, from, to, items, time.Now())
		fyne.Do(func() {
			if u.ctx.Err() != nil || version != u.request {
				return
			}
			u.routeReady = true
			u.progress.Stop()
			u.progress.Hide()
			u.planButton.Enable()
			if err != nil {
				u.status.SetText("Não encontramos uma rota. Confira os locais e tente novamente.")
				u.tripWeather.SetText("Rota indisponível no momento.")
				u.maybeReady()
				return
			}
			u.last = &result
			u.mapView.SetJourney(result)
			u.renderResults(result)
			u.status.SetText("Tudo pronto. Explore o clima no mapa.")
			u.maybeReady()
		})
	}()
}

func (u *application) renderResults(result domain.Journey) {
	u.duration.SetText(utils.FormatDuration(result.Route.Duration))
	u.distance.SetText("· " + utils.FormatDistance(result.Route.DistanceM))
	available, raining := 0, 0
	for _, point := range result.Weather {
		if point.Weather != nil {
			available++
			if point.Weather.PrecipitationMM > 0 || point.Weather.Code >= 51 {
				raining++
			}
		}
	}
	if available == 0 {
		u.tripWeather.SetText("Não foi possível consultar o clima do trajeto.")
	} else if raining > 0 {
		u.tripWeather.SetText("Há indicação de precipitação ao longo do caminho.")
	} else {
		u.tripWeather.SetText("Sem precipitação indicada nas regiões consultadas.")
	}
	u.detail.SetText("Clique nas áreas do mapa para ver as condições.")
}

func (u *application) scheduleArea() {
	if u.ctx == nil || u.ctx.Err() != nil {
		return
	}
	u.areaRequest++
	version := u.areaRequest
	if u.areaTimer != nil {
		u.areaTimer.Stop()
	}
	if u.areaCancel != nil {
		u.areaCancel()
	}
	delay := max(800*time.Millisecond, time.Until(u.nextArea))
	u.areaTimer = time.AfterFunc(delay, func() {
		fyne.Do(func() {
			if u.ctx.Err() == nil && version == u.areaRequest {
				u.loadArea(version)
			}
		})
	})
}

func (u *application) loadArea(version uint64) {
	if u.mapView.snapshot().zoom < 9 {
		u.mapView.SetArea(domain.WeatherArea{})
		u.areaReady = true
		u.temperature.Text = "—°"
		u.temperature.Refresh()
		u.weatherCondition.SetText("Aproxime o mapa")
		u.weatherMeta.SetText("Veja o clima em escala regional")
		u.weatherTime.SetText("Use o botão + para aproximar")
		u.maybeReady()
		return
	}
	left, top, right, bottom := u.mapView.ViewBounds()
	ctx, cancel := context.WithTimeout(u.ctx, 20*time.Second)
	u.areaCancel = cancel
	u.nextArea = time.Now().Add(3 * time.Second)
	u.weatherTime.SetText("Atualizando o clima da região…")
	go func() {
		defer cancel()
		area, err := u.areas.Area(ctx, left, top, right, bottom)
		fyne.Do(func() {
			if u.ctx.Err() != nil || version != u.areaRequest {
				return
			}
			u.areaReady = true
			if err != nil {
				u.mapView.SetArea(domain.WeatherArea{})
				u.temperature.Text = "—°"
				u.temperature.Refresh()
				u.weatherCondition.SetText("Clima indisponível")
				u.weatherMeta.SetText("Verifique a conexão")
				u.weatherTime.SetText("Tente atualizar em instantes")
				u.maybeReady()
				return
			}
			u.mapView.SetArea(area)
			x, y := utils.WorldPixel(u.mapView.Center(), 0)
			value, ok := weather.SampleArea(area, x, y)
			if ok {
				u.temperature.Text = fmt.Sprintf("%.0f°", value.TemperatureC)
				u.temperature.Refresh()
				u.weatherCondition.SetText(weather.Condition(value))
				u.weatherMeta.SetText(fmt.Sprintf("Vento %.0f km/h · %.1f mm", value.WindKMH, value.PrecipitationMM))
				u.weatherTime.SetText("Atualizado às " + value.At.Local().Format("15:04"))
			} else {
				u.temperature.Text = "—°"
				u.temperature.Refresh()
				u.weatherCondition.SetText("Dados parciais na região")
				u.weatherMeta.SetText("Algumas áreas estão sem dados")
				u.weatherTime.SetText("Tente atualizar em instantes")
			}
			u.maybeReady()
		})
	}()
}

func (u *application) maybeReady() {
	if u.onReady != nil && u.routeReady && u.areaReady {
		callback := u.onReady
		u.onReady = nil
		callback(u.window)
	}
}

func (u *application) showIncidents() {
	content := container.NewVBox()
	items := u.store.List(time.Now())
	if u.last != nil {
		items = journey.Nearby(items, u.last.Route, time.Now())
	}
	if len(items) == 0 {
		content.Add(wrapped("Nenhum relato local recente próximo deste trajeto."))
	}
	for _, item := range items {
		content.Add(heading(string(item.Kind)))
		content.Add(wrapped(item.Description))
		content.Add(widget.NewLabel("Válido até " + item.ExpiresAt.Local().Format("15:04")))
		content.Add(widget.NewSeparator())
	}
	content.Add(wrapped("Relatos ficam neste computador e valem por 2 horas. São considerados próximos quando estão a até 300 m do trajeto."))
	scroll := container.NewVScroll(content)
	scroll.SetMinSize(fyne.NewSize(420, 260))
	dialog.ShowCustom("Ocorrências no caminho", "Fechar", scroll, u.window)
}
func (u *application) addIncident() { u.incidentDialog().Show() }
func (u *application) incidentDialog() *dialog.FormDialog {
	position := widget.NewEntry()
	position.SetText(utils.FormatCoordinate(u.selected))
	position.Validator = func(value string) error { _, err := utils.ParseCoordinate(value); return err }
	kind := widget.NewSelect([]string{string(domain.SlowTraffic), string(domain.RoadBlock), string(domain.FloodReport)}, nil)
	kind.SetSelected(string(domain.SlowTraffic))
	description := widget.NewEntry()
	description.SetPlaceHolder("O que aconteceu neste local?")
	description.Validator = func(value string) error {
		if utf8.RuneCountInString(strings.TrimSpace(value)) > 240 {
			return fmt.Errorf("use até 240 caracteres")
		}
		return nil
	}
	form := dialog.NewForm("Relatar neste ponto do mapa", "Salvar relato", "Cancelar", []*widget.FormItem{widget.NewFormItem("Tipo", kind), widget.NewFormItem("Descrição", description), widget.NewFormItem("Posição", position)}, func(ok bool) {
		if !ok {
			return
		}
		c, err := utils.ParseCoordinate(position.Text)
		if err != nil {
			dialog.ShowError(err, u.window)
			return
		}
		_, err = u.store.Add(domain.IncidentKind(kind.Selected), c, description.Text, time.Now())
		if err != nil {
			dialog.ShowError(err, u.window)
			return
		}
		if u.last != nil {
			u.last.Incidents = journey.Nearby(u.store.List(time.Now()), u.last.Route, time.Now())
		}
		u.detail.SetText("Relato salvo. Você pode consultá-lo em Ocorrências.")
	}, u.window)
	form.Resize(fyne.NewSize(520, 300))
	return form
}
