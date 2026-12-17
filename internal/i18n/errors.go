package i18n

import "maps"

// Error translates project diagnostics without changing external error text.
func (l Locale) Error(err error) string {
	if err == nil {
		return ""
	}
	if e, ok := err.(interface{ Localize(Locale) string }); ok {
		return e.Localize(l)
	}
	return err.Error()
}

type diagnostic struct {
	id    string
	data  Data
	cause error
}

func NewError(id string, data ...Data) error {
	return Wrap(nil, id, data...)
}

// Wrap preserves the original cause for errors.Is/As. {{.Err}} is resolved
// only when the caller knows which language to display.
func Wrap(cause error, id string, data ...Data) error {
	e := &diagnostic{id: id, cause: cause}
	if len(data) > 0 {
		e.data = maps.Clone(data[0])
	}
	return e
}

func (e *diagnostic) Unwrap() error { return e.cause }
func (e *diagnostic) Error() string { return e.Localize(Locale{}) }

func (e *diagnostic) Localize(l Locale) string {
	if e.cause == nil {
		return l.T(e.id, e.data)
	}
	data := make(Data, len(e.data)+1)
	maps.Copy(data, e.data)
	data["Err"] = l.Error(e.cause)
	return l.T(e.id, data)
}
