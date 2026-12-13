package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	zone "github.com/lrstanley/bubblezone"

	"anki/internal/deckbuilder"
	"anki/internal/deckbuilder/usecase"
	"anki/internal/flashcard"
)

// Service is the inbound port the UI drives. It is an alias of usecase.Service so
// the package depends on the use-case port only and never on the adapters.
type Service = usecase.Service

// state enumerates the screens of the UI and the flow between them.
type state int

const (
	stateDeckPick     state = iota // 1. choose a deck
	stateModePick                  // 2. choose add vs. scan
	stateAddInput                  // 3a. type a word
	stateAddLoading                // 3b. PreviewWord (lookup) in flight
	stateAddVariants               // 3b'. several variants: pick the ones to add
	stateAddPreview                // 3c. show the card, await confirm
	stateAddEdit                   // 3c'. edit the card's Front/Back before adding
	stateAddSaving                 // 3d. AddNote in flight
	stateAddResult                 // 3e. show note id or error
	stateScanLoading               // 4a. ScanDeck in flight
	stateScanList                  // 4b. review suggestions
	stateApplyLoading              // 4c. Apply in flight
	stateScanSummary               // 4d. updated/skipped summary
)

const (
	modeAddTitle  = "Add word"
	modeScanTitle = "Scan deck"
)

// listItem is a single row in the deck and mode pickers.
type listItem struct {
	title string
	desc  string
}

func (i listItem) Title() string { return i.title }

func (i listItem) Description() string { return i.desc }

func (i listItem) FilterValue() string { return i.title }

// Model is the root Bubble Tea model. It depends only on the Service port.
type Model struct {
	svc    Service
	styles Styles
	zones  *zone.Manager // records where tappable zones landed in the last View
	state  state

	// mouse tap tracking: pressedZone is the zone hit by the last left press
	// ("" if it missed every zone); pressSeen records whether a left press
	// arrived since the last release.
	pressedZone string
	pressSeen   bool

	width  int
	height int

	deck           flashcard.DeckName
	hasDefaultDeck bool

	deckList list.Model
	modeList list.Model
	input    textinput.Model
	spinner  spinner.Model

	// completions of the typed word, shown under the input; compHighlight is
	// the highlighted row or noHighlight.
	completions   []deckbuilder.Completion
	compHighlight int

	// add preview/result
	previewNote flashcard.Note
	lastLemma   string // last word submitted for lookup, kept to refill the input
	lastID      uint64
	lastErr     error

	// add variants: the looked-up word's variants, which are checked, the row
	// under the cursor, and the results of the last multi-variant add (nil
	// after a single-card add).
	variants       []deckbuilder.Variant
	variantChecked []bool
	variantCursor  int
	batch          []addResult

	// add edit: Front is a single line, Back is multi-line, Translation (the
	// question of the reverse card) is a single line. editFocus is 0 for the
	// Front field, 1 for Back, 2 for Translation. manualEdit is true when the editor
	// was opened directly from the input screen (ctrl+e) rather than from a
	// preview, so esc returns to the input instead of a non-existent preview.
	editFront       textinput.Model
	editBack        textarea.Model
	editTranslation textinput.Model
	editFocus       int
	manualEdit      bool
	// editSeedTranslation is the Translation field as the editor opened it
	// (single-line, so a multi-line value is flattened): while the field still
	// equals it, the user has not touched the reverse question.
	editSeedTranslation string
	// variantEdit is true when the editor edits the variant under the cursor,
	// so save and esc return to the variants screen.
	variantEdit bool

	// scan/apply
	suggestions []deckbuilder.Suggestion
	cursor      int
	scanOffset  int // first visible suggestion row
	selected    map[int]bool
	// scan summary: updated notes, updates Anki rejected, and rows left
	// unfilled for want of a card (skipped plus unchecked ambiguous ones)
	updated int
	failed  int
	skipped int
}

// New builds the UI. When defaultDeck is non-empty the deck picker is skipped and
// the UI opens on the mode screen for that deck.
func New(svc usecase.Service, defaultDeck string) *Model {
	st := DefaultStyles()

	ti := textinput.New()
	ti.Placeholder = "German word…"
	ti.Prompt = "› "
	ti.CharLimit = 64

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = st.Selected

	editFront := textinput.New()
	editFront.Prompt = "› "
	editFront.CharLimit = 128

	editBack := textarea.New()
	editBack.Prompt = "  "
	editBack.ShowLineNumbers = false
	editBack.CharLimit = 2048

	editTranslation := textinput.New()
	editTranslation.Prompt = "› "
	editTranslation.CharLimit = 256

	delegate := list.NewDefaultDelegate()
	delegate.Styles.SelectedTitle = st.Selected
	delegate.Styles.SelectedDesc = st.Faint

	zones := zone.New()
	deckList := list.New(nil, zoneDelegate{DefaultDelegate: delegate, zones: zones, prefix: zoneDeckRow}, 0, 0)
	deckList.Title = "Pick a deck"
	deckList.SetShowStatusBar(false)
	deckList.SetShowHelp(false)
	deckList.SetFilteringEnabled(false)
	deckList.Styles.Title = st.Title

	modeList := list.New([]list.Item{
		listItem{title: modeAddTitle, desc: "Add a single word to the deck"},
		listItem{title: modeScanTitle, desc: "Scan the deck and fill in blanks"},
	}, zoneDelegate{DefaultDelegate: delegate, zones: zones, prefix: zoneModeRow}, 0, 0)
	modeList.Title = "Choose a mode"
	modeList.SetShowStatusBar(false)
	modeList.SetShowHelp(false)
	modeList.SetFilteringEnabled(false)
	modeList.Styles.Title = st.Title

	m := &Model{
		svc:             svc,
		styles:          st,
		zones:           zones,
		input:           ti,
		spinner:         sp,
		deckList:        deckList,
		modeList:        modeList,
		compHighlight:   noHighlight,
		editFront:       editFront,
		editBack:        editBack,
		editTranslation: editTranslation,
		selected:        map[int]bool{},
	}

	if defaultDeck != "" {
		m.deck = flashcard.DeckName(defaultDeck)
		m.hasDefaultDeck = true
		m.state = stateModePick
	} else {
		m.state = stateDeckPick
	}

	return m
}

// Init kicks off the deck fetch unless a default deck was supplied.
func (m *Model) Init() tea.Cmd {
	if m.hasDefaultDeck {
		return nil
	}

	return decksCmd(m.svc)
}

// Update is the pure transition function. Service methods are never called here
// directly — only through the tea.Cmds returned alongside the next model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.setSize(msg.Width, msg.Height)
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd

		m.spinner, cmd = m.spinner.Update(msg)

		return m, cmd

	case decksMsg:
		m.setDecks(msg.decks)
		return m, nil
	case decksErrMsg:
		m.lastErr = msg.err
		m.state = stateDeckPick

		return m, nil

	case completeMsg:
		m.applyCompletions(msg)
		return m, nil

	case previewDoneMsg:
		m.lastErr = nil

		if len(msg.variants) > 1 {
			m.showVariants(msg.variants)
			return m, nil
		}

		m.previewNote = msg.variants[0].Note
		m.state = stateAddPreview

		return m, nil
	case addDoneMsg:
		m.lastID = msg.id
		m.lastErr = nil
		m.batch = nil
		m.state = stateAddResult

		return m, nil
	case addErrMsg:
		m.lastErr = msg.err
		m.batch = nil
		m.state = stateAddResult

		return m, nil
	case addBatchDoneMsg:
		m.lastErr = nil
		m.batch = msg.results
		m.state = stateAddResult

		return m, nil
	case lookupErrMsg:
		m.lastErr = msg.err
		m.batch = nil
		m.state = stateAddResult

		return m, nil

	case scanDoneMsg:
		m.setSuggestions(msg.suggestions)
		return m, nil
	case scanErrMsg:
		m.lastErr = msg.err
		m.state = stateScanSummary

		return m, nil

	case applyDoneMsg:
		m.updated = msg.updated
		m.failed = msg.failed
		m.skipped = m.notFilled()
		m.lastErr = nil
		m.state = stateScanSummary

		return m, nil
	case applyErrMsg:
		m.lastErr = msg.err
		m.state = stateScanSummary

		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return m, tea.Quit
		}
		// 'q' quits everywhere except while typing into a text field.
		if msg.String() == "q" && m.state != stateAddInput && m.state != stateAddEdit {
			return m, tea.Quit
		}

		return m.handleKey(msg)
	}

	return m, nil
}

// startMode launches the chosen mode from the mode picker.
func (m *Model) startMode(title string) (tea.Model, tea.Cmd) {
	switch title {
	case modeAddTitle:
		m.state = stateAddInput
		m.input.Reset()
		m.clearCompletions()

		return m, m.input.Focus()
	case modeScanTitle:
		m.state = stateScanLoading
		return m, tea.Batch(m.spinner.Tick, scanDeckCmd(m.svc, m.deck))
	}

	return m, nil
}

// returnToInput goes back to the word-input screen. When prefill is true the last
// submitted word is restored (cursor at the end) so it can be edited, and its
// completions are requested; otherwise the field is cleared for a fresh word.
func (m *Model) returnToInput(prefill bool) (tea.Model, tea.Cmd) {
	m.state = stateAddInput
	m.clearCompletions()

	if prefill && m.lastLemma != "" {
		m.input.SetValue(m.lastLemma)
		m.input.CursorEnd()

		return m, tea.Batch(m.input.Focus(), m.inputChanged())
	}

	m.input.Reset()

	return m, m.input.Focus()
}

// enterEdit seeds the edit fields from the current preview, or from the variant
// under the cursor on the variants screen, and opens the editor with the Front
// field focused.
func (m *Model) enterEdit() (tea.Model, tea.Cmd) {
	note := m.previewNote

	m.variantEdit = m.state == stateAddVariants
	if m.variantEdit {
		note = m.variants[m.variantCursor].Note
	}

	m.editFront.SetValue(note.Front)
	m.editBack.SetValue(note.Back)
	m.editTranslation.SetValue(note.Translation)
	m.editSeedTranslation = m.editTranslation.Value()
	m.editFocus = 0
	m.manualEdit = false
	m.state = stateAddEdit

	return m, m.focusEditField()
}

// enterManualEdit skips the dictionary lookup: it seeds a blank card from the
// typed word (Front = word, empty Back, tagged manual) and opens the editor on
// the Back field so the translation can be filled in by hand. It reuses the
// edit→preview→add path — ctrl+s returns to the preview, enter writes it to Anki.
func (m *Model) enterManualEdit(lemma string) (tea.Model, tea.Cmd) {
	m.lastLemma = lemma
	m.previewNote = flashcard.Note{
		Front: lemma,
		Tags:  []string{"german", "manual"},
	}
	m.input.Blur()
	m.editFront.SetValue(lemma)
	m.editBack.SetValue("")
	m.editTranslation.SetValue("")
	m.editSeedTranslation = ""
	m.editFocus = 1 // focus the Back field — the Front is already the word
	m.manualEdit = true
	m.variantEdit = false
	m.state = stateAddEdit

	return m, m.focusEditField()
}

// focusEditField focuses the field named by editFocus and blurs the others,
// returning the focused field's cursor-blink command.
func (m *Model) focusEditField() tea.Cmd {
	m.blurEditFields()

	switch m.editFocus {
	case 0:
		return m.editFront.Focus()
	case 2:
		return m.editTranslation.Focus()
	default:
		return m.editBack.Focus()
	}
}

func (m *Model) blurEditFields() {
	m.editFront.Blur()
	m.editBack.Blur()
	m.editTranslation.Blur()
}

// chosenSuggestions returns the selected, non-skipped suggestions to apply.
func (m *Model) chosenSuggestions() []deckbuilder.Suggestion {
	chosen := make([]deckbuilder.Suggestion, 0, len(m.suggestions))
	for i, s := range m.suggestions {
		if m.selected[i] && !s.Skipped {
			chosen = append(chosen, s)
		}
	}

	return chosen
}

// setDecks loads the deck picker from a Decks result.
func (m *Model) setDecks(decks []flashcard.DeckName) {
	items := make([]list.Item, 0, len(decks))
	for _, d := range decks {
		items = append(items, listItem{title: string(d), desc: "Anki deck"})
	}

	m.deckList.SetItems(items)
	m.state = stateDeckPick
}

// setSuggestions loads the review screen, preselecting every fillable suggestion
// that has a single variant; an ambiguous one waits for the user's choice.
func (m *Model) setSuggestions(suggestions []deckbuilder.Suggestion) {
	m.suggestions = suggestions

	m.selected = make(map[int]bool, len(suggestions))
	for i, s := range suggestions {
		if !s.Skipped && !s.Ambiguous() {
			m.selected[i] = true
		}
	}

	m.cursor = 0
	m.scanOffset = 0
	m.state = stateScanList
}

// editorChrome counts the rows of the editor besides the Back textarea and the
// footer: the title, the deck line, a blank line, the Front label, the Front
// input, a blank line, the Back label, a blank line, the Translation label,
// the Translation input and the blank line before the footer.
const editorChrome = 11

// setSize keeps the embedded components sized to the window.
func (m *Model) setSize(w, h int) {
	m.width, m.height = w, h

	m.resizeLists()

	iw := w - 8
	if iw > 0 {
		m.input.Width = iw
		m.editFront.Width = iw
		m.editTranslation.Width = iw
	}

	if tw := w - 4; tw > 0 {
		m.editBack.SetWidth(tw)
	}

	m.clampScanOffset()
	m.clampHighlight()

	if h > 0 {
		footer := lipgloss.Height(m.renderButtons(editButtons()))
		m.editBack.SetHeight(clamp(h-editorChrome-footer, 2, 6))
	} else {
		m.editBack.SetHeight(6)
	}
}

func clamp(v, lo, hi int) int {
	return max(lo, min(v, hi))
}

// View renders the active screen and strips the zone markers, recording where
// each tappable zone landed so mouse events can be hit-tested. The view is
// clipped to the window height first, because Bubble Tea drops the top lines of
// an overflowing view and zone coordinates must match what is on screen.
func (m *Model) View() string {
	return m.zones.Scan(clipToHeight(m.render(), m.height))
}

// clipToHeight drops the top lines that do not fit in h rows, exactly as Bubble
// Tea's renderer does, so zone coordinates match what is actually on screen.
// A zero height (no WindowSizeMsg yet) leaves the view untouched.
func clipToHeight(view string, h int) string {
	if h <= 0 {
		return view
	}

	lines := strings.Split(view, "\n")
	if len(lines) <= h {
		return view
	}

	return strings.Join(lines[len(lines)-h:], "\n")
}

// render draws the active screen with zone markers still in place.
func (m *Model) render() string {
	switch m.state {
	case stateDeckPick:
		return m.viewWithError(m.deckList.View()) + "\n" + m.renderButtons(m.buttons())
	case stateModePick:
		return m.modeList.View() + "\n" + m.renderButtons(m.buttons())
	case stateAddInput:
		return m.viewAddInput()
	case stateAddLoading:
		return m.styles.Title.Render(" Looking up ") + "\n\n" +
			m.spinner.View() + " " + m.styles.Faint.Render("searching the dictionary…")
	case stateAddVariants:
		return m.viewAddVariants()
	case stateAddPreview:
		return m.viewAddPreview()
	case stateAddEdit:
		return m.viewAddEdit()
	case stateAddSaving:
		return m.styles.Title.Render(" Adding ") + "\n\n" +
			m.spinner.View() + " " + m.styles.Faint.Render("contacting Anki…")
	case stateAddResult:
		return m.viewAddResult()
	case stateScanLoading:
		return m.styles.Title.Render(" Scanning ") + "\n\n" +
			m.spinner.View() + " " + m.styles.Faint.Render("looking for blanks…")
	case stateScanList:
		return m.viewScanList()
	case stateApplyLoading:
		return m.styles.Title.Render(" Applying ") + "\n\n" +
			m.spinner.View() + " " + m.styles.Faint.Render("updating notes…")
	case stateScanSummary:
		return m.viewScanSummary()
	}

	return ""
}

func (m *Model) viewWithError(body string) string {
	if m.lastErr == nil {
		return body
	}

	return body + "\n" + m.styles.Err.Render("error: "+m.lastErr.Error())
}

func (m *Model) viewAddInput() string {
	var b strings.Builder
	b.WriteString(m.styles.Title.Render(" Add a word "))
	b.WriteString("\n")
	b.WriteString(m.styles.Faint.Render("deck: " + string(m.deck)))
	b.WriteString("\n\n")
	b.WriteString(m.styles.ActiveInput.Render(m.input.View()))
	b.WriteString("\n")
	b.WriteString(m.viewCompletions())
	b.WriteString("\n")
	b.WriteString(m.renderButtons(m.buttons()))

	return b.String()
}

// viewAddPreview renders the card that PreviewWord built and asks the user to
// confirm before it is written to Anki.
func (m *Model) viewAddPreview() string {
	var b strings.Builder
	b.WriteString(m.styles.Title.Render(" Preview "))
	b.WriteString("\n")
	b.WriteString(m.styles.Faint.Render("deck: " + string(m.deck)))
	b.WriteString("\n\n")

	front := m.previewNote.Front
	b.WriteString(m.styles.Faint.Render("Front  "))
	b.WriteString(m.styles.Gender(firstArticle(front)).Render(front))
	b.WriteString("\n")

	b.WriteString(m.styles.Faint.Render("Back   "))

	for i, line := range strings.Split(m.previewNote.Back, "\n") {
		if i > 0 {
			b.WriteString("       ")
		}

		b.WriteString(m.styles.Item.Render(line))
		b.WriteString("\n")
	}

	// The question of the reverse (Russian to German) card; a dash when the
	// note will have none.
	reverse := m.previewNote.Translation
	if reverse == "" {
		reverse = "—"
	}

	b.WriteString(m.styles.Faint.Render("Reverse: "))

	for i, line := range strings.Split(reverse, "\n") {
		if i > 0 {
			b.WriteString("         ")
		}

		b.WriteString(m.styles.Item.Render(line))
		b.WriteString("\n")
	}

	if len(m.previewNote.Tags) > 0 {
		b.WriteString(m.styles.Faint.Render("tags   " + strings.Join(m.previewNote.Tags, ", ")))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(m.renderButtons(m.buttons()))

	return b.String()
}

// viewAddEdit renders the Front/Back/Translation editor opened from the preview.
func (m *Model) viewAddEdit() string {
	var b strings.Builder
	b.WriteString(m.styles.Title.Render(" Edit "))
	b.WriteString("\n")
	b.WriteString(m.styles.Faint.Render("deck: " + string(m.deck)))
	b.WriteString("\n\n")

	b.WriteString(m.zones.Mark(zoneFieldFrontLabel, m.fieldLabel("Front", m.editFocus == 0)))
	b.WriteString("\n")
	b.WriteString(m.zones.Mark(zoneFieldFront, m.editFront.View()))
	b.WriteString("\n\n")

	b.WriteString(m.zones.Mark(zoneFieldBackLabel, m.fieldLabel("Back", m.editFocus == 1)))
	b.WriteString("\n")
	b.WriteString(m.zones.Mark(zoneFieldBack, m.editBack.View()))
	b.WriteString("\n\n")

	b.WriteString(m.zones.Mark(zoneFieldTranslationLabel, m.fieldLabel("Translation", m.editFocus == 2)))
	b.WriteString("\n")
	b.WriteString(m.zones.Mark(zoneFieldTranslation, m.editTranslation.View()))
	b.WriteString("\n\n")

	b.WriteString(m.renderButtons(m.buttons()))

	return b.String()
}

// fieldLabel renders an edit-field label, accented when the field is focused.
func (m *Model) fieldLabel(name string, active bool) string {
	if active {
		return m.styles.Selected.Render("▌ " + name)
	}

	return m.styles.Faint.Render("  " + name)
}

func (m *Model) viewAddResult() string {
	var b strings.Builder
	b.WriteString(m.styles.Title.Render(" Result "))
	b.WriteString("\n\n")

	switch {
	case m.lastErr != nil:
		b.WriteString(m.styles.Err.Render("✗ " + m.lastErr.Error()))
	case m.batch != nil:
		b.WriteString(m.viewBatchResult())
	default:
		b.WriteString(m.styles.OK.Render(fmt.Sprintf("✓ added note %d", m.lastID)))
	}

	b.WriteString("\n\n")
	b.WriteString(m.renderButtons(m.buttons()))

	return b.String()
}

// flattenReplacer turns a preview into a single line.
var flattenReplacer = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ")

func (m *Model) viewScanList() string {
	var b strings.Builder
	b.WriteString(m.styles.Title.Render(" Suggestions "))
	b.WriteString("\n\n")

	if len(m.suggestions) == 0 {
		b.WriteString(m.styles.Faint.Render("nothing to fill — every note is complete."))
		b.WriteString("\n\n")
		b.WriteString(m.renderButtons(m.buttons()))

		return b.String()
	}

	end := min(m.scanOffset+m.scanWindow(), len(m.suggestions))

	for i := m.scanOffset; i < end; i++ {
		s := m.suggestions[i]

		cursor := "  "
		if i == m.cursor {
			cursor = m.styles.Selected.Render("▌ ")
		}

		box := "[ ]"
		if s.Skipped {
			box = m.styles.Warn.Render("[-]")
		} else if m.selected[i] {
			box = m.styles.Checkbox.Render("[x]")
		}

		line := m.styles.Gender(articleOf(s)).Render(s.Lemma)

		detail := s.Preview
		if s.Skipped {
			detail = m.styles.Skipped.Render("skipped: " + s.Reason)
		}

		detail = flattenReplacer.Replace(detail)

		if !s.Skipped && s.Ambiguous() {
			// Show which variant is active, so the choice is visible.
			detail = m.styles.Warn.Render(fmt.Sprintf("? %d/%d", s.Chosen+1, len(s.Choices))) + " " +
				m.styles.Gender(firstArticle(s.Front)).Render(s.Front) + "  " + detail
		}

		row := fmt.Sprintf("%s%s %s  %s", cursor, box, line, detail)
		b.WriteString(m.zones.Mark(zoneScanRow+strconv.Itoa(i), m.fitRow(row)))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(m.renderButtons(m.buttons()))

	return b.String()
}

func (m *Model) viewScanSummary() string {
	var b strings.Builder
	b.WriteString(m.styles.Title.Render(" Summary "))
	b.WriteString("\n\n")

	if m.lastErr != nil {
		b.WriteString(m.styles.Err.Render("✗ " + m.lastErr.Error()))
	} else {
		b.WriteString(m.styles.OK.Render(fmt.Sprintf("✓ updated %d", m.updated)))
		b.WriteString("   ")

		failed := fmt.Sprintf("failed %d", m.failed)
		if m.failed > 0 {
			b.WriteString(m.styles.Err.Render(failed))
		} else {
			b.WriteString(m.styles.Faint.Render(failed))
		}

		b.WriteString("   ")
		b.WriteString(m.styles.Warn.Render(fmt.Sprintf("skipped %d", m.skipped)))
	}

	b.WriteString("\n\n")
	b.WriteString(m.renderButtons(m.buttons()))

	return b.String()
}

// articleOf extracts a German article ("der"/"die"/"das") from a suggestion's
// fields or preview so the lemma can be tinted by gender.
func articleOf(s deckbuilder.Suggestion) string {
	for _, v := range s.Fields {
		if a := firstArticle(v); a != "" {
			return a
		}
	}

	return firstArticle(s.Preview)
}

func firstArticle(text string) string {
	for w := range strings.FieldsSeq(strings.ToLower(text)) {
		switch w {
		case "der", "die", "das":
			return w
		}
	}

	return ""
}
