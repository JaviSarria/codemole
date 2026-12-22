package desktop

import (
	"bufio"
	"io"
	"strings"
)

type Mode uint8

const (
	Endpoint Mode = iota
	Function
)

var Templates = [...]string{
	"Seleccionar plantilla...", "Spring - Endpoint", "Spring - Funcion",
	"FastAPI - Endpoint", "FastAPI - Funcion", "Gin - Endpoint", "Gin - Funcion",
}

type State struct {
	Language, EndpointValue, FunctionValue, Class, Package, Module string
	Path, Output, DB, JavaParser                                   string
	Mode                                                           Mode
}

func NewState() State { return State{Language: "java", Path: ""} }

func (s State) Validate() []string {
	var errors []string
	if strings.TrimSpace(s.Path) == "" {
		errors = append(errors, "El campo 'Source path' es obligatorio.")
	}
	if s.Mode == Endpoint {
		if strings.TrimSpace(s.EndpointValue) == "" {
			errors = append(errors, "El campo 'Endpoint' es obligatorio en modo endpoint.")
		}
		return errors
	}
	if strings.TrimSpace(s.FunctionValue) == "" {
		errors = append(errors, "El campo 'Funcion' es obligatorio en modo funcion.")
	}
	switch s.Language {
	case "java":
		if strings.TrimSpace(s.Class) == "" {
			errors = append(errors, "Para Java en modo funcion, '--clase' es obligatorio.")
		}
		if strings.TrimSpace(s.Package) == "" {
			errors = append(errors, "Para Java en modo funcion, '--paquete' es obligatorio.")
		}
	case "python":
		if strings.TrimSpace(s.Class) == "" {
			errors = append(errors, "Para Python en modo funcion, '--clase' es obligatorio.")
		}
		if strings.TrimSpace(s.Module) == "" {
			errors = append(errors, "Para Python en modo funcion, '--modulo' es obligatorio.")
		}
	case "go":
		if strings.TrimSpace(s.Module) == "" {
			errors = append(errors, "Para Go en modo funcion, '--modulo' es obligatorio.")
		}
	}
	return errors
}

func (s *State) ApplyTemplate(index int) {
	switch index {
	case 1:
		s.Language, s.Mode, s.EndpointValue = "java", Endpoint, "/api/users"
		s.FunctionValue, s.Class, s.Package, s.Module = "", "", "", ""
	case 2:
		s.Language, s.Mode, s.EndpointValue = "java", Function, ""
		s.FunctionValue, s.Class, s.Package, s.Module = "getUserById", "UserController", "com.example.users", ""
	case 3:
		s.Language, s.Mode, s.EndpointValue = "python", Endpoint, "/items/{id}"
		s.FunctionValue, s.Class, s.Package, s.Module = "", "", "", ""
	case 4:
		s.Language, s.Mode, s.EndpointValue = "python", Function, ""
		s.FunctionValue, s.Class, s.Package, s.Module = "get_item", "ItemService", "", "services.items"
	case 5:
		s.Language, s.Mode, s.EndpointValue = "go", Endpoint, "/health"
		s.FunctionValue, s.Class, s.Package, s.Module = "", "", "", ""
	case 6:
		s.Language, s.Mode, s.EndpointValue = "go", Function, ""
		s.FunctionValue, s.Class, s.Package, s.Module = "GetHealth", "", "", "handlers"
	}
}

func (s State) BuildArgs() []string {
	args := []string{"--lang", s.Language}
	if s.Mode == Endpoint {
		args = append(args, "--endpoint", strings.TrimSpace(s.EndpointValue))
	} else {
		args = append(args, "--funcion", strings.TrimSpace(s.FunctionValue))
		for _, field := range [][2]string{{"--clase", s.Class}, {"--paquete", s.Package}, {"--modulo", s.Module}} {
			if value := strings.TrimSpace(field[1]); value != "" {
				args = append(args, field[0], value)
			}
		}
	}
	args = append(args, "--path", strings.TrimSpace(s.Path))
	for _, field := range [][2]string{{"--output", s.Output}, {"--db", s.DB}, {"--java-parser", s.JavaParser}} {
		if value := strings.TrimSpace(field[1]); value != "" {
			args = append(args, field[0], value)
		}
	}
	return args
}

func StreamOutput(source io.Reader, prefix string, emit func(string)) error {
	reader := bufio.NewReader(source)
	for {
		line, err := reader.ReadString('\n')
		if line != "" {
			line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
			emit(prefix + line)
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}
