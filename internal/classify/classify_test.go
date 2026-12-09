package classify

import (
	"testing"

	"github.com/blezek/lapdog/internal/sessionyaml"
)

func TestCareerMode(t *testing.T) {
	info, err := sessionyaml.Parse([]byte(`
WeekendInfo:
 AIRosterName: "Career Roster"
SessionInfo:
 Sessions:
 - SessionNum: 0
   SessionType: Practice
 - SessionNum: 1
   SessionType: Lone Qualify
 - SessionNum: 2
   SessionType: Race
DriverInfo:
 DriverCarIdx: 0
 Drivers:
 - CarIdx: 0
   CarIsAI: 0
 - CarIdx: 1
   CarIsAI: 1
`))
	if err != nil {
		t.Fatal(err)
	}
	for num, want := range []struct {
		sessionType SessionType
		label       string
	}{
		{TypePractice, "Career Practice"},
		{TypeQualify, "Career Qualifying"},
		{TypeRace, "Career Race"},
	} {
		t.Run(want.label, func(t *testing.T) {
			got := Classify(info, num)
			expected := Result{SessionType: want.sessionType, EventContext: ContextCareer, AIOpponentCount: 1, AIDetection: AIDetectField}
			got.RawSessionType = ""
			if got != expected || Label(got.SessionType, got.EventContext) != want.label {
				t.Errorf("classification and label = %+v, %q, want %+v, %q", got, Label(got.SessionType, got.EventContext), expected, want.label)
			}
		})
	}
	info.WeekendInfo.AIRosterName = "My Career Roster"
	if got := Classify(info, 0).EventContext; got != ContextAI {
		t.Errorf("custom AI roster context = %q, want AI", got)
	}
}
