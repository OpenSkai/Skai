package main

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// What a test gave the program and what came back is written down, one line for each, to the
// file that SKAI3_RUNS names.
var runsFile = sync.OnceValue(func() *os.File {
	path := os.Getenv("SKAI3_RUNS")
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		panic(err)
	}
	return f
})

func writeRun(test, spec, function string, input, output any) {
	if runsFile() == nil {
		return
	}
	line, err := json.Marshal(object{"case": test, "function": function, "input": input, "output": output, "spec": spec})
	if err != nil {
		panic(err)
	}
	if _, err := runsFile().Write(append(line, '\n')); err != nil {
		panic(err)
	}
}

func (w *world) wrote(function string, input, output any) {
	if !w.quiet {
		writeRun(w.t.Name(), w.spec, function, input, output)
	}
}

// about says which sentence of the specification a test is about, which has to be in it.
func (w *world) about(sentence string) {
	w.t.Helper()
	if text := specText(); text != "" && !strings.Contains(text, oneLine(sentence)) {
		w.t.Fatalf("SPEC.md does not say %q", sentence)
	}
	w.spec = sentence
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

var specText = sync.OnceValue(func() string {
	b, _ := os.ReadFile("../SPEC.md")
	return oneLine(string(b))
})

var situationName = regexp.MustCompile(`^TestS(\d\d)`)

// sentences are what the other tests are about.
var sentences = map[string]string{
	"TestAnswerBeforeView":               "An answer to an act never waits for a view.",
	"TestAnswersBeforeViews":             "The answer to an act is always told before any view, on the same connection, whose state has the act in it, if the act was asked for on this connection and is not a retry.",
	"TestBrokenByItsNumber":              "It prints `{\"n\",\"broken\": why}` for each that does not.",
	"TestAsked":                          "anything else, or a request that makes no sense",
	"TestAskingForANamelessFunction":     "anything else, or a request that makes no sense",
	"TestBadWorkers":                     "When either is passed, when it returns more than a line may hold, or when it ends, the worker is killed and what it said of this step is thrown away.",
	"TestBusy":                           "At most 64 acts of one actor wait for commands. While they do, one more request of this actor is answered with the error `busy`, and may be sent again.",
	"TestCanvasGestures":                 "`made` is one of",
	"TestChangesAtRandom":                "It also checks that each crossing follows from what is before it, as this file says",
	"TestClosingWaitsForCommands":        "Commands still running are waited for.",
	"TestDamageThatDoesNotOpen":          "Any other damage, and a `put` that does not follow the state it should, is an error, and the file is left as it is.",
	"TestEnvironment":                    "Studio's environment is the supervisor's own, with `SKAI_SUPERVISED=1` added. That is how it knows that descriptors 3 and 4 are these pipes. Neither the worker nor a command is given it by the supervisor.",
	"TestExactNumbers":                   "a number that a binary64 cannot give back",
	"TestFailedDisk":                     "Every entry is synced before the next is written and before anybody is answered",
	"TestFollowing":                      "After it there is at most one *outstanding* view for each session and core",
	"TestFollowingEnds":                  "A session that ended is not followed any more.",
	"TestHostErrors":                     "anything it cannot do",
	"TestInconclusive":                   "If a core that came out before is now stopped by a limit, it prints",
	"TestKilledWhileOpening":             "What was kept is synced before anything is answered.",
	"TestLastWords":                      "It is there once for every Studio that ran, and always before the exit",
	"TestLongLines":                      "A line is at most 4 MiB",
	"TestMeasure":                        "A stroke saves as much, within a tenth, on 10 and on 2,000 strokes, with one sync",
	"TestMemoryOfTheNextAction":          "It may use 256 MiB; this is sampled from outside, so it can be passed for a moment.",
	"TestNumbersAndTextsAsJavaScript":    "numbers and strings written as ECMAScript's `JSON.stringify` does",
	"TestOrderOfViews":                   "for each such session in the order they were opened",
	"TestOutbox":                         "`outbox.star` shows a second core",
	"TestReports":                        "Reports of pages that came in since the entry before go first in it",
	"TestRequestsAtOnce":                 "JSON lines, one connection for each of",
	"TestSomethingLeftBehind":            "Nothing else is taken for an exit.",
	"TestStartErrors":                    "the same name twice for one actor is an error at the start",
	"TestStateHandle":                    "What a place holds is written `[index, act]`",
	"TestStudioAndAFailedDisk":           "Every entry is synced before the next is written and before anybody is answered",
	"TestStudioCloses":                   "If Studio said `close`, its exit is wanted, and the supervisor ends, with 0 if Studio exited with 0 and else with 1.",
	"TestTerminateInterrupted":           "whether it was signalled is unknown",
	"TestTheHostGoesAway":                "closing it ends nothing",
	"TestTheLastAsk":                     "The 101st ask of an action, whatever it asks, goes to `authority`",
	"TestTheLogAsWritten":                "A crossing is one of",
	"TestTimeOfACommand":                 "what a command takes does not count",
	"TestTimeOfAnAction":                 "An action may use two seconds of it, added up over all its steps",
	"TestTornLines":                      "A last line without its newline was being written: it is moved to `FILE.cut` and reported on stderr.",
	"TestVerifyAndIndexCommands":         "`skai3 verify LOG` runs every crossing that can be run again",
	"TestVerifyCatchesWhatDoesNotRepeat": "prints `{\"n\",\"recorded\",\"again\"}` for each that differs",
	"TestVerifyFollowing":                "a view that continues one that was installed",
	"TestWhatSurvivesStudio":             "it stays open forever, and nothing runs it again",
	"TestWhoIsAsked":                     "Before a `put`, the supervisor looks at each place that would then hold something else, or the same by another act, and at the act that `state now` says left it as it is.",
	"TestWhoMaySay":                      "anything it cannot do",
	"TestWorkerHasNothing":               "It is the same program, has no other files, no environment and no way to reach the log",
}

// sentence is the situation in the specification that a test is named after, or what it is about.
func sentence(test string) string {
	m := situationName.FindStringSubmatch(test)
	if m == nil {
		name, _, _ := strings.Cut(test, "/")
		return sentences[name]
	}
	text := specText()
	start := strings.Index(text, "## Situations")
	if start < 0 {
		return "situation " + m[1]
	}
	text = text[start:]
	number := strings.TrimPrefix(m[1], "0") + ". "
	from := strings.Index(text, " "+number)
	if from < 0 {
		return "situation " + m[1]
	}
	text = text[from+1:]
	if to := regexp.MustCompile(` \d+\. [A-Z]| ## `).FindStringIndex(text); to != nil {
		text = text[:to[0]]
	}
	return text
}

func TestSentences(t *testing.T) {
	if specText() == "" {
		t.Skip("no SPEC.md beside this")
	}
	for test, about := range sentences {
		if !strings.Contains(specText(), oneLine(about)) {
			t.Errorf("SPEC.md does not say what %s is about: %s", test, about)
		}
	}
	for test, want := range map[string]string{
		"TestS01StrokeSurvives": "1. Draw a stroke, close, open: the same place, handle and numbers, bit for bit.",
		"TestS39CannotBeRun":    "39. Studio cannot be run: the supervisor ends with 1 at once, and the log says `unrun`.",
	} {
		same(t, test, sentence(test), want)
	}
}
