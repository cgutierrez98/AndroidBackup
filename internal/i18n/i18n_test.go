package i18n

import (
	"reflect"
	"testing"
)

func TestAllTranslationsPopulated(t *testing.T) {
	for _, lang := range []Language{English, Spanish} {
		bundle, ok := translations[lang]
		if !ok {
			t.Fatalf("missing translation bundle for %q", lang)
		}
		v := reflect.ValueOf(bundle)
		typ := v.Type()
		for i := 0; i < v.NumField(); i++ {
			field := typ.Field(i)
			if field.Type.Kind() != reflect.String {
				continue
			}
			if v.Field(i).String() == "" {
				t.Errorf("language %q has empty translation for field %s", lang, field.Name)
			}
		}
	}
}
