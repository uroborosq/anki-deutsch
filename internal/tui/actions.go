package tui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"anki/internal/flashcard"
)

// action is a user intent, independent of how it was triggered. Key presses
// (keys.go) and taps (mouse.go) are both translated into actions and executed by
// do, so a key and its button can never behave differently.
type action int

const (
	actNone             action = iota
	actSelect                  // confirm the highlighted deck/mode list item
	actBack                    // go back / cancel on the current screen
	actQuit                    // leave the program
	actLookup                  // look the typed word up in the dictionary
	actManual                  // skip the dictionary and edit a blank card
	actClear                   // clear the word input
	actAdd                     // write the previewed note to Anki
	actEdit                    // open the editor seeded from the preview
	actSave                    // commit the editor back into the preview
	actFocusFront              // focus the Front field of the editor
	actFocusBack               // focus the Back field of the editor
	actFocusTranslation        // focus the Translation field of the editor
	actNextWord                // leave the result screen for the next word
	actToggle                  // toggle the suggestion or variant under the cursor
	actVariant                 // switch the suggestion under the cursor to its next variant
	actApply                   // apply the selected suggestions
	actMenu                    // return from the scan summary to the mode picker
	actPrevPage                // previous page of the active list
	actNextPage                // next page of the active list
)

// do executes an action on the current screen. Callers pass actions valid for
// the current state (keyAction and buttons guarantee that); actAdd and actApply,
// the only actions that write to Anki, are additionally guarded here as defence
// in depth.
func (m *Model) do(act action) (tea.Model, tea.Cmd) {
	switch act {
	case actQuit:
		return m, tea.Quit
	case actSelect:
		return m.selectCurrent()
	case actBack:
		return m.back()
	case actLookup:
		return m.lookup()
	case actManual:
		lemma := strings.TrimSpace(m.input.Value())
		if lemma == "" {
			return m, nil
		}

		return m.enterManualEdit(lemma)
	case actClear:
		m.input.Reset()
		m.clearCompletions()

		return m, nil
	case actAdd:
		if m.state == stateAddVariants {
			return m.addChecked()
		}

		if m.state != stateAddPreview {
			return m, nil
		}

		m.state = stateAddSaving

		return m, tea.Batch(m.spinner.Tick, addNoteCmd(m.svc, m.deck, m.previewNote))
	case actEdit:
		return m.enterEdit()
	case actSave:
		return m.saveEdit()
	case actFocusFront:
		m.editFocus = 0
		return m, m.focusEditField()
	case actFocusBack:
		m.editFocus = 1
		return m, m.focusEditField()
	case actFocusTranslation:
		m.editFocus = 2
		return m, m.focusEditField()
	case actNextWord:
		// On failure (e.g. the word was not found, or any selected variant was
		// not added) keep the word so it can be fixed or retried; only when
		// every card was added start fresh.
		return m.returnToInput(m.lastErr != nil || m.batchAdded() < len(m.batch))
	case actToggle:
		m.toggleCurrent()
		return m, nil
	case actVariant:
		m.nextVariant()
		return m, nil
	case actApply:
		if m.state != stateScanList {
			return m, nil
		}

		chosen := m.chosenSuggestions()
		m.state = stateApplyLoading

		return m, tea.Batch(m.spinner.Tick, applyCmd(m.svc, chosen))
	case actMenu:
		m.state = stateModePick
		return m, nil
	case actPrevPage:
		m.page(-1)
		return m, nil
	case actNextPage:
		m.page(1)
		return m, nil
	case actNone:
	}

	return m, nil
}

// selectCurrent confirms the highlighted item of the deck or mode picker.
func (m *Model) selectCurrent() (tea.Model, tea.Cmd) {
	switch m.state {
	case stateDeckPick:
		if it, ok := m.deckList.SelectedItem().(listItem); ok {
			m.deck = flashcard.DeckName(it.title)
			m.state = stateModePick
		}
	case stateModePick:
		if it, ok := m.modeList.SelectedItem().(listItem); ok {
			return m.startMode(it.title)
		}
	default:
	}

	return m, nil
}

// back leaves the current screen for the previous one.
func (m *Model) back() (tea.Model, tea.Cmd) {
	switch m.state {
	case stateModePick:
		if !m.hasDefaultDeck {
			m.lastErr = nil
			m.state = stateDeckPick
		}
	case stateAddInput:
		m.input.Blur()
		m.state = stateModePick
	case stateAddPreview, stateAddVariants:
		// Discard the preview but keep the word so it can be corrected.
		return m.returnToInput(true)
	case stateAddEdit:
		m.blurEditFields()

		// Manual entry has no preview to fall back to — go straight back to the
		// word input, keeping the typed word so it can be retried.
		if m.manualEdit {
			return m.returnToInput(true)
		}

		if m.variantEdit {
			m.state = stateAddVariants
			return m, nil
		}

		m.state = stateAddPreview
	case stateScanList:
		m.state = stateModePick
	default:
	}

	return m, nil
}

// lookup submits the typed word to the dictionary, or the highlighted
// completion's lemma when a completion row is highlighted.
func (m *Model) lookup() (tea.Model, tea.Cmd) {
	m.takeHighlighted()

	lemma := strings.TrimSpace(m.input.Value())
	if lemma == "" {
		return m, nil
	}

	m.lastLemma = lemma
	m.state = stateAddLoading

	return m, tea.Batch(m.spinner.Tick, previewWordCmd(m.svc, lemma))
}

// saveEdit commits the editor fields into previewNote and returns to the
// preview, or into the edited variant and returns to the variants screen.
func (m *Model) saveEdit() (tea.Model, tea.Cmd) {
	note := &m.previewNote
	m.state = stateAddPreview

	if m.variantEdit {
		note = &m.variants[m.variantCursor].Note
		m.state = stateAddVariants
	}

	oldBack := note.Back
	note.Front = strings.TrimSpace(m.editFront.Value())
	note.Back = strings.TrimRight(m.editBack.Value(), "\n")

	switch {
	case m.editTranslation.Value() != m.editSeedTranslation:
		note.Translation = strings.TrimSpace(m.editTranslation.Value())
	case slices.Contains(note.Tags, "manual") && note.Translation != "" && note.Translation == oldBack:
		// Untouched, and it was the copy of a hand-written Back (below): it
		// follows the Back, so fixing a typo there fixes the reverse question.
		// A dictionary card's Translation is never rewritten behind the user.
		note.Translation = note.Back
	default:
		// Untouched: keep the stored value, which the single-line field may
		// only show flattened.
	}

	// A hand-written Back is the translation itself, so it doubles as the
	// reverse question unless the user typed a different one. A dictionary
	// card left without a Translation stays without a reverse card.
	if m.manualEdit && note.Translation == "" {
		note.Translation = note.Back
	}

	m.blurEditFields()

	return m, nil
}

// toggleCurrent flips the variant under the cursor on the variants screen, or
// the selection of the suggestion under the cursor; skipped suggestions cannot
// be selected.
func (m *Model) toggleCurrent() {
	if m.state == stateAddVariants {
		if len(m.variants) > 0 {
			m.variantChecked[m.variantCursor] = !m.variantChecked[m.variantCursor]
		}

		return
	}

	if len(m.suggestions) > 0 && !m.suggestions[m.cursor].Skipped {
		m.selected[m.cursor] = !m.selected[m.cursor]
	}
}

// nextVariant switches the suggestion under the cursor to its next variant; a
// suggestion with one variant or none is left as is.
func (m *Model) nextVariant() {
	if m.state != stateScanList || len(m.suggestions) == 0 {
		return
	}

	s := m.suggestions[m.cursor]
	m.suggestions[m.cursor] = s.Choose(s.Chosen + 1)
}
