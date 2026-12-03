package tui

import (
	"cmp"
	"slices"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/model"
)

type processSection struct {
	buildSystem model.BuildSystem
	title       string
	processes   []model.Process
	rows        []displayRow
	composition model.RuntimeComposition
	summary     model.ResourceSummary
	collapsed   bool
}

type visualLineKind int

const (
	visualSectionHeader visualLineKind = iota
	visualColumnHeader
	visualProcessRow
	visualBlank
)

type visualLine struct {
	kind          visualLineKind
	sectionIndex  int
	rowIndex      int // index in m.displayRows, or -1 for non-process lines
	localRowIndex int // index in section.rows, or -1 for non-process lines
}

// buildSections partitions processes by EffectiveBuildSystem in deterministic
// model.BuildSystemOrder, omitting empty sections. Sorting happens inside each
// section with deterministic fallback to RSS when a JVM-only sort field does
// not apply to a native/mixed section.
func (m *Model) buildSections() ([]processSection, []displayRow, []visualLine) {
	if len(m.processes) == 0 {
		return nil, nil, nil
	}
	grouped := make(map[model.BuildSystem][]model.Process)
	for _, p := range m.processes {
		bs := p.EffectiveBuildSystem()
		grouped[bs] = append(grouped[bs], p)
	}

	sections := make([]processSection, 0, len(grouped))
	displayRows := make([]displayRow, 0, len(m.processes))
	visualLines := make([]visualLine, 0, len(m.processes)+len(grouped)*3)

	for _, bs := range model.BuildSystemOrder {
		procs := grouped[bs]
		if len(procs) == 0 {
			continue
		}
		composition := model.ClassifyRuntimeComposition(procs)
		sortField := effectiveSectionSortField(m.sortField, bs, composition, procs)
		sorted := append([]model.Process(nil), procs...)
		sortProcessSlice(sorted, sortField, m.sortOrder == SortAsc)

		var rows []displayRow
		if m.groupedView {
			rows = m.hierarchy.rows(sorted, true)
		} else {
			rows = make([]displayRow, 0, len(sorted))
			for _, p := range sorted {
				rows = append(rows, displayRow{process: p, target: p})
			}
		}

		collapsed := m.collapsedSections[bs]
		secIdx := len(sections)
		sec := processSection{
			buildSystem: bs,
			title:       strings.ToUpper(model.BuildSystemDisplayName(bs)),
			processes:   sorted,
			rows:        rows,
			composition: composition,
			summary:     model.AggregateResources(sorted),
			collapsed:   collapsed,
		}
		sections = append(sections, sec)

		if secIdx > 0 {
			visualLines = append(visualLines, visualLine{
				kind:          visualBlank,
				sectionIndex:  secIdx,
				rowIndex:      -1,
				localRowIndex: -1,
			})
		}
		visualLines = append(visualLines, visualLine{
			kind:          visualSectionHeader,
			sectionIndex:  secIdx,
			rowIndex:      -1,
			localRowIndex: -1,
		})
		if collapsed {
			continue
		}
		visualLines = append(visualLines, visualLine{
			kind:          visualColumnHeader,
			sectionIndex:  secIdx,
			rowIndex:      -1,
			localRowIndex: -1,
		})
		for localIdx, r := range rows {
			globalIdx := len(displayRows)
			displayRows = append(displayRows, r)
			visualLines = append(visualLines, visualLine{
				kind:          visualProcessRow,
				sectionIndex:  secIdx,
				rowIndex:      globalIdx,
				localRowIndex: localIdx,
			})
		}
	}

	return sections, displayRows, visualLines
}

func effectiveSectionSortField(field SortField, bs model.BuildSystem, comp model.RuntimeComposition, procs []model.Process) SortField {
	if field != SortHeapUsed && field != SortHeapCommitted && field != SortHeapMax {
		return field
	}
	if isJVMColumnSection(bs, comp, procs) {
		return field
	}
	return SortRSS
}

func isJVMColumnSection(bs model.BuildSystem, comp model.RuntimeComposition, procs []model.Process) bool {
	if comp == model.RuntimeCompositionJVMOnly {
		return true
	}
	if bs == model.BuildSystemGradle {
		hasJVM := false
		for _, p := range procs {
			switch p.EffectiveRuntime() {
			case model.RuntimeNative:
				return false
			case model.RuntimeJVM:
				hasJVM = true
			}
		}
		return hasJVM
	}
	return false
}

func sortProcessSlice(procs []model.Process, field SortField, asc bool) {
	slices.SortStableFunc(procs, func(a, b model.Process) int {
		order := compareProcesses(a, b, field)
		if order == 0 {
			return cmp.Compare(a.PID, b.PID)
		}
		if asc {
			return order
		}
		return -order
	})
}

func (m *Model) visualLineForRow(rowIdx int) int {
	for i, vl := range m.visualLines {
		if vl.kind == visualProcessRow && vl.rowIndex == rowIdx {
			return i
		}
	}
	return -1
}

func (m *Model) sectionIndexForRow(rowIdx int) int {
	for _, vl := range m.visualLines {
		if vl.kind == visualProcessRow && vl.rowIndex == rowIdx {
			return vl.sectionIndex
		}
	}
	return -1
}

func (m *Model) toggleSelectedSectionCollapse() {
	if len(m.sections) == 0 {
		return
	}
	if m.collapsedSections == nil {
		m.collapsedSections = make(map[model.BuildSystem]bool)
	}
	idx := m.selectedIndex()
	secIdx := -1
	if idx >= 0 {
		secIdx = m.sectionIndexForRow(idx)
	}
	if secIdx < 0 {
		// All sections may be collapsed; expand the first collapsed section.
		for _, sec := range m.sections {
			if m.collapsedSections[sec.buildSystem] {
				delete(m.collapsedSections, sec.buildSystem)
				break
			}
		}
	} else {
		bs := m.sections[secIdx].buildSystem
		m.collapsedSections[bs] = !m.collapsedSections[bs]
	}
	m.refreshDisplayRows()
	m.reconcileSelection()
	m.ensureSelectionVisible()
}

func (m *Model) toggleAllSectionsCollapse() {
	if len(m.sections) == 0 {
		return
	}
	if m.collapsedSections == nil {
		m.collapsedSections = make(map[model.BuildSystem]bool)
	}
	anyCollapsed := false
	for _, sec := range m.sections {
		if m.collapsedSections[sec.buildSystem] {
			anyCollapsed = true
			break
		}
	}
	if anyCollapsed {
		clear(m.collapsedSections)
	} else {
		for _, sec := range m.sections {
			m.collapsedSections[sec.buildSystem] = true
		}
	}
	m.refreshDisplayRows()
	m.reconcileSelection()
	m.ensureSelectionVisible()
}

func (m *Model) reconcileSelection() {
	if len(m.displayRows) == 0 {
		m.selectedPID = 0
		m.selectedStartMs = 0
		m.offset = 0
		return
	}
	if m.selectedIndex() < 0 {
		m.selectedPID = int64(m.displayRows[0].process.PID)
		m.selectedStartMs = m.displayRows[0].process.StartTimeMs
	}
}
