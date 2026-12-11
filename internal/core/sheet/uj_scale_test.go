package sheet

import "testing"

func TestUJScalingACellKeepsItsUnitAndLayout(t *testing.T) {
	for _, c := range []struct {
		text, want string
		factor     float64
		comma      bool
	}{
		{"1 kg", "2 kg", 2, false},
		{"250 g", "375 g", 1.5, false},
		{"250g", "500g", 2, false},
		{"3 huevos", "6 huevos", 2, false},
		{"1,5 kg", "3 kg", 2, true},
		{"0,75 l", "1,5 l", 2, true},
		{"$4.50", "$9.00", 2, false},
		{"1,200", "2,400", 2, false},
		{"12,50 €", "25,00 €", 2, true},
		{"25%", "50%", 2, false},
		{"12", "6", 0.5, false},
		{"2 tazas", "1 tazas", 0.5, false},
		{"0,75 l", "0,375 l", 0.5, true},
		{"1,250", "416.6667", 1.0 / 3, false},
		{"0.1", "0.3", 3, false},
	} {
		s := FromRows([][]string{{"Item"}, {c.text}}, WithDecimalComma(c.comma))
		if !s.ScaleCell(Ref{Row: 1}, c.factor) {
			t.Errorf("%q × %v was left alone", c.text, c.factor)
			continue
		}
		if got := s.Text(Ref{Row: 1}); got != c.want {
			t.Errorf("%q × %v = %q, want %q", c.text, c.factor, got, c.want)
		}
	}
}

func TestUJScalingLeavesTextDatesAndFormulasAlone(t *testing.T) {
	for _, text := range []string{"2024-03-01", "v1.2", "Q3 2027", "Step 2", "n/a", "", "=A1*2", "1/2 cup", "$4 kg"} {
		s := FromRows([][]string{{"Item"}, {text}})
		if s.ScaleCell(Ref{Row: 1}, 2) || s.Text(Ref{Row: 1}) != text {
			t.Errorf("%q must stay as written, got %q", text, s.Text(Ref{Row: 1}))
		}
	}
}

func TestUJAScaleFactorReadsBothDecimalStyles(t *testing.T) {
	for text, want := range map[string]float64{"2": 2, "x3": 3, "×1.5": 1.5, "150%": 1.5, "0.5": 0.5} {
		if got, ok := FromRows(nil).ParseFactor(text); !ok || got != want {
			t.Errorf("%q reads as %v %v", text, got, ok)
		}
	}
	if got, ok := FromRows(nil, WithDecimalComma(true)).ParseFactor("1,5"); !ok || got != 1.5 {
		t.Errorf("1,5 under decimal commas reads as %v", got)
	}
	for _, text := range []string{"", "double", "$2", "2024-01-01"} {
		if _, ok := FromRows(nil).ParseFactor(text); ok {
			t.Errorf("%q is not a factor", text)
		}
	}
}
