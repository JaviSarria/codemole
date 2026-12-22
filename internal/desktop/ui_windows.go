//go:build windows

package desktop

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

type window struct {
	state                                             State
	main                                              *walk.MainWindow
	lang, template                                    *walk.ComboBox
	endpointMode, functionMode                        *walk.RadioButton
	entryLabel, classLabel, packageLabel, moduleLabel *walk.Label
	entry, class, pkg, module                         *walk.LineEdit
	path, output, db, javaParser                      *walk.LineEdit
	fields                                            map[string]*walk.LineEdit
	logs                                              *walk.TextEdit
	preview                                           *walk.LineEdit
	run                                               *walk.PushButton
}

func Run() error {
	w := &window{state: NewState(), fields: make(map[string]*walk.LineEdit)}
	var main *walk.MainWindow
	err := (MainWindow{
		AssignTo: &main, Title: "codemole desktop", Size: Size{Width: 1100, Height: 820}, MinSize: Size{Width: 900, Height: 680},
		Layout: VBox{MarginsZero: false},
		Children: []Widget{
			Label{Text: "codemole desktop", Font: Font{PointSize: 16, Bold: true}},
			Label{Text: "Frontend de escritorio para ejecutar codemole por endpoint o por funcion"},
			GroupBox{Title: "Plantillas", Layout: HBox{}, Children: []Widget{
				ComboBox{AssignTo: &w.template, Model: Templates[:]},
				PushButton{Text: "Aplicar plantilla", OnClicked: w.applyTemplate},
				Label{Text: "Las plantillas rellenan lenguaje, modo y parametros principales con ejemplos editables."},
			}},
			GroupBox{Title: "Configuracion base", Layout: Grid{Columns: 2}, Children: []Widget{
				Label{Text: "Lenguaje"}, ComboBox{AssignTo: &w.lang, Model: []string{"java", "python", "go"}, OnCurrentIndexChanged: w.refreshFields},
				Label{Text: "Modo"}, RadioButtonGroupBox{Layout: HBox{}, Buttons: []RadioButton{
					{AssignTo: &w.endpointMode, Text: "Endpoint", OnClicked: w.refreshFields},
					{AssignTo: &w.functionMode, Text: "Funcion", OnClicked: w.refreshFields},
				}},
				Label{AssignTo: &w.entryLabel, Text: "Endpoint"}, LineEdit{AssignTo: &w.entry},
				Label{AssignTo: &w.classLabel, Text: "Clase"}, LineEdit{AssignTo: &w.class},
				Label{AssignTo: &w.packageLabel, Text: "Paquete"}, LineEdit{AssignTo: &w.pkg},
				Label{AssignTo: &w.moduleLabel, Text: "Modulo"}, LineEdit{AssignTo: &w.module},
			}},
			GroupBox{Title: "Rutas y opciones opcionales", Layout: Grid{Columns: 3}, Children: []Widget{
				Label{Text: "Source path"}, LineEdit{AssignTo: &w.path}, PushButton{Text: "Elegir carpeta", OnClicked: func() { w.chooseFolder("path") }},
				Label{Text: "Output"}, LineEdit{AssignTo: &w.output}, PushButton{Text: "Elegir carpeta", OnClicked: func() { w.chooseFolder("output") }},
				Label{Text: "DB"}, LineEdit{AssignTo: &w.db}, PushButton{Text: "Elegir archivo", OnClicked: func() { w.chooseFile("db") }},
				Label{Text: "Java parser JAR"}, LineEdit{AssignTo: &w.javaParser}, PushButton{Text: "Elegir archivo", OnClicked: func() { w.chooseFile("java-parser") }},
			}},
			Composite{Layout: HBox{}, Children: []Widget{
				PushButton{AssignTo: &w.run, Text: "Ejecutar codemole", OnClicked: w.startRun},
				PushButton{Text: "Abrir output", OnClicked: w.openOutput},
				PushButton{Text: "Ayuda de parametros", OnClicked: w.showHelp},
			}},
			Label{Text: "Comando ejecutado"}, LineEdit{AssignTo: &w.preview, ReadOnly: true},
			Label{Text: "Salida"}, TextEdit{AssignTo: &w.logs, ReadOnly: true, VScroll: true},
		},
	}).Create()
	if err != nil {
		return err
	}
	w.main = main
	w.fields = map[string]*walk.LineEdit{"entry": w.entry, "class": w.class, "package": w.pkg, "module": w.module, "path": w.path, "output": w.output, "db": w.db, "java-parser": w.javaParser}
	w.template.SetCurrentIndex(0)
	w.lang.SetCurrentIndex(0)
	w.endpointMode.SetChecked(true)
	w.refreshFields()
	main.Run()
	return nil
}

func (w *window) stateFromControls() State {
	s := w.state
	if w.lang.CurrentIndex() >= 0 {
		s.Language = []string{"java", "python", "go"}[w.lang.CurrentIndex()]
	}
	if w.functionMode.Checked() {
		s.Mode = Function
	} else {
		s.Mode = Endpoint
	}
	get := func(k string) string {
		if e := w.fields[k]; e != nil {
			return e.Text()
		}
		return ""
	}
	if s.Mode == Endpoint {
		s.EndpointValue = get("entry")
	} else {
		s.FunctionValue = get("entry")
	}
	s.Class, s.Package, s.Module = get("class"), get("package"), get("module")
	s.Path, s.Output, s.DB, s.JavaParser = get("path"), get("output"), get("db"), get("java-parser")
	return s
}

func (w *window) refreshFields() {
	if w.main == nil {
		return
	}
	function := w.functionMode.Checked()
	if function {
		w.entryLabel.SetText("Funcion")
	} else {
		w.entryLabel.SetText("Endpoint")
	}
	w.fields["entry"].SetToolTipText(helpFor(map[bool]string{true: "--funcion", false: "--endpoint"}[function]))
	classVisible, packageVisible, moduleVisible := function && w.lang.CurrentIndex() != 2, function && w.lang.CurrentIndex() == 0, function && w.lang.CurrentIndex() != 0
	w.classLabel.SetVisible(classVisible)
	w.fields["class"].SetVisible(classVisible)
	w.packageLabel.SetVisible(packageVisible)
	w.fields["package"].SetVisible(packageVisible)
	w.moduleLabel.SetVisible(moduleVisible)
	w.fields["module"].SetVisible(moduleVisible)
}

func (w *window) applyTemplate() {
	if w.template.CurrentIndex() == 0 {
		return
	}
	w.state = w.stateFromControls()
	w.state.ApplyTemplate(w.template.CurrentIndex())
	w.lang.SetCurrentIndex(map[string]int{"java": 0, "python": 1, "go": 2}[w.state.Language])
	if w.state.Mode == Function {
		w.functionMode.SetChecked(true)
	} else {
		w.endpointMode.SetChecked(true)
	}
	values := map[string]string{"entry": w.state.EndpointValue, "class": w.state.Class, "package": w.state.Package, "module": w.state.Module}
	for k, v := range values {
		w.fields[k].SetText(v)
	}
	w.refreshFields()
}

func (w *window) showHelp() {
	text := "--lang: " + helpFor("--lang") + "\r\n\r\n" +
		"--endpoint: " + helpFor("--endpoint") + "\r\n\r\n" +
		"--funcion: " + helpFor("--funcion") + "\r\n\r\n" +
		"--clase: " + helpFor("--clase") + "\r\n\r\n" +
		"--paquete: " + helpFor("--paquete") + "\r\n\r\n" +
		"--modulo: " + helpFor("--modulo") + "\r\n\r\n" +
		"--path: " + helpFor("--path") + "\r\n\r\n" +
		"--output: " + helpFor("--output") + "\r\n\r\n" +
		"--db: " + helpFor("--db") + "\r\n\r\n" +
		"--java-parser: " + helpFor("--java-parser")
	walk.MsgBox(w.main, "Ayuda de parametros", text, walk.MsgBoxIconInformation)
}

func (w *window) chooseFolder(key string) {
	var d walk.FileDialog
	d.Title = "Elegir carpeta"
	if ok, err := d.ShowBrowseFolder(w.main); err == nil && ok {
		w.fields[key].SetText(d.FilePath)
	}
}
func (w *window) chooseFile(key string) {
	var d walk.FileDialog
	d.Title = "Elegir archivo"
	if ok, err := d.ShowOpen(w.main); err == nil && ok {
		w.fields[key].SetText(d.FilePath)
	}
}
func (w *window) appendLog(text string) { w.logs.AppendText(text) }

func (w *window) startRun() {
	s := w.stateFromControls()
	if errs := s.Validate(); len(errs) > 0 {
		w.logs.SetText(strings.Join(errs, "\r\n"))
		return
	}
	args := s.BuildArgs()
	exe, err := os.Executable()
	if err != nil {
		w.logs.SetText(err.Error())
		return
	}
	bin, dir, err := detectRunner(exe)
	if err != nil {
		w.logs.SetText(err.Error())
		return
	}
	preview := append([]string{bin}, args...)
	w.preview.SetText(strings.Join(preview, " "))
	w.run.SetEnabled(false)
	w.logs.SetText("")
	go w.runProcess(bin, dir, args)
}

func detectRunner(executable string) (string, string, error) {
	dir := filepath.Dir(executable)
	sibling := filepath.Join(dir, "codemole.exe")
	if _, err := os.Stat(sibling); err == nil {
		return sibling, "", nil
	}
	for _, start := range []string{dir, workingDirectory()} {
		root := start
		for {
			if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
				return "go", root, nil
			}
			parent := filepath.Dir(root)
			if parent == root {
				break
			}
			root = parent
		}
	}
	return "", "", fmt.Errorf("no se encontro codemole.exe ni el modulo Go desde %q", dir)
}
func workingDirectory() string {
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return cwd
}

func (w *window) runProcess(bin, dir string, args []string) {
	defer w.main.Synchronize(func() { w.run.SetEnabled(true) })
	cmd := exec.Command(bin, args...)
	if dir != "" {
		cmd = exec.Command(bin, append([]string{"run", "./cmd/codemole", "--"}, args...)...)
		cmd.Dir = dir
	}
	stdout, e1 := cmd.StdoutPipe()
	stderr, e2 := cmd.StderrPipe()
	if e1 != nil || e2 != nil {
		w.main.Synchronize(func() { w.appendLog(fmt.Sprintf("[stderr] %v\r\n", firstErr(e1, e2))) })
		return
	}
	if err := cmd.Start(); err != nil {
		w.main.Synchronize(func() { w.appendLog(fmt.Sprintf("[stderr] No se pudo iniciar el proceso: %v\r\n", err)) })
		return
	}
	w.main.Synchronize(func() { w.appendLog("Iniciando proceso...\r\n") })
	var readers sync.WaitGroup
	readers.Add(2)
	consume := func(r io.Reader, prefix string) {
		defer readers.Done()
		if streamErr := StreamOutput(r, prefix, func(line string) { w.main.Synchronize(func() { w.appendLog(line + "\r\n") }) }); streamErr != nil {
			w.main.Synchronize(func() { w.appendLog("[stderr] Error leyendo salida: " + streamErr.Error() + "\r\n") })
		}
	}
	go consume(stdout, " ")
	go consume(stderr, "[stderr] ")
	err := cmd.Wait()
	readers.Wait()
	code := 0
	if err != nil {
		code = 1
		if x, ok := err.(*exec.ExitError); ok {
			code = x.ExitCode()
		}
	}
	w.main.Synchronize(func() { w.appendLog(fmt.Sprintf("\r\nProceso finalizado con codigo: %d\r\n", code)) })
}
func firstErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}
func (w *window) openOutput() {
	p := strings.TrimSpace(w.fields["output"].Text())
	if p != "" {
		if _, err := os.Stat(p); err != nil {
			return
		}
		_ = exec.Command("explorer", p).Start()
	}
}

func helpFor(flag string) string {
	switch flag {
	case "--lang":
		return "Language / framework: java | python | go"
	case "--endpoint":
		return "HTTP endpoint to trace, e.g. /api/users or /items/{id}. Cannot be combined with --funcion."
	case "--funcion":
		return "Function or method name to trace. Cannot be combined with --endpoint."
	case "--clase":
		return "Class name. Required with --funcion for Java and Python."
	case "--paquete":
		return "Package name. Required with --funcion for Java."
	case "--modulo":
		return "Module name. Required with --funcion for Python and Go."
	case "--path":
		return "Root directory of the source code to analyse. Default: current directory."
	case "--output":
		return "Base output directory. A sub-folder named after endpoint or function is created inside."
	case "--db":
		return "Path to the skip-symbols SQLite database. Created and seeded on first run."
	case "--java-parser":
		return "Path to java-parser.jar for CFG-enriched Java sequence diagrams."
	default:
		return "No help available for this parameter."
	}
}
