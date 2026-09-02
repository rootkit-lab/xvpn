package api

import (
	"fmt"
	"hash/fnv"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const maxColumnNameRunes = 64

type renameColumnRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type removeColumnRequest struct {
	Column      string `json:"column"`
	MoveItemsTo string `json:"move_items_to"`
}

var labelColorPalette = []string{
	"1d76db", "0366d6", "0e8a16", "5319e7", "d93f0b", "fbca04", "006b75", "c5def5", "b60205", "cfd3d7",
}

func labelColor(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.HasPrefix(lower, "area/"):
		return "006b75"
	case strings.HasPrefix(lower, "phase/"):
		return "5319e7"
	case strings.HasPrefix(lower, "type/"):
		return "1d76db"
	case strings.HasPrefix(lower, "priority/"):
		return "d93f0b"
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(lower))
	return labelColorPalette[int(h.Sum32())%len(labelColorPalette)]
}

func normalizeColumnNames(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("é necessário manter pelo menos uma coluna")
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]string, len(raw))
	for _, col := range raw {
		name := strings.TrimSpace(col)
		if name == "" || utf8.RuneCountInString(name) > maxColumnNameRunes {
			return nil, fmt.Errorf("nome de coluna inválido")
		}
		key := strings.ToLower(name)
		if prev, ok := seen[key]; ok {
			return nil, fmt.Errorf("colunas duplicadas: %q e %q", prev, name)
		}
		seen[key] = name
		out = append(out, name)
	}
	return out, nil
}

func resolveCreateColumns(template string, override []string) ([]string, error) {
	if len(override) > 0 {
		return normalizeColumnNames(override)
	}
	_, cols, ok := workTemplate(template)
	if !ok {
		return nil, fmt.Errorf("template inválido")
	}
	return cols, nil
}

func (a *App) patchWorkProjectColumns(tx *gorm.DB, wp *store.WorkProject, req patchWorkProjectRequest) (int, string, error) {
	if req.Columns != nil {
		next, err := normalizeColumnNames(*req.Columns)
		if err != nil {
			return 400, err.Error(), nil
		}
		for _, old := range wp.Columns {
			if _, ok := matchColumn(next, old); ok {
				continue
			}
			var count int64
			if err := tx.Model(&store.WorkItem{}).Where("work_project_id = ? AND column = ?", wp.ID, old).Count(&count).Error; err != nil {
				return 500, "erro interno", err
			}
			if count > 0 {
				return 400, "use remove_column para remover coluna com items", nil
			}
		}
		wp.Columns = next
	}
	if req.AddColumn != nil {
		name := strings.TrimSpace(*req.AddColumn)
		if name == "" || utf8.RuneCountInString(name) > maxColumnNameRunes {
			return 400, "add_column inválido", nil
		}
		if _, ok := matchColumn(wp.Columns, name); ok {
			return 409, "coluna já existe", nil
		}
		wp.Columns = append(wp.Columns, name)
	}
	if req.RenameColumn != nil {
		from := strings.TrimSpace(req.RenameColumn.From)
		to := strings.TrimSpace(req.RenameColumn.To)
		if from == "" || to == "" || utf8.RuneCountInString(to) > maxColumnNameRunes {
			return 400, "rename_column inválido", nil
		}
		fromCanon, okFrom := matchColumn(wp.Columns, from)
		if !okFrom {
			return 404, "coluna de origem não encontrada", nil
		}
		if _, okTo := matchColumn(wp.Columns, to); okTo && !strings.EqualFold(fromCanon, to) {
			return 409, "coluna de destino já existe", nil
		}
		for i, col := range wp.Columns {
			if strings.EqualFold(col, fromCanon) {
				wp.Columns[i] = to
				break
			}
		}
		if err := tx.Model(&store.WorkItem{}).
			Where("work_project_id = ? AND column = ?", wp.ID, fromCanon).
			Update("column", to).Error; err != nil {
			return 500, "erro interno", err
		}
	}
	if req.RemoveColumn != nil {
		col := strings.TrimSpace(req.RemoveColumn.Column)
		if col == "" {
			return 400, "remove_column inválido", nil
		}
		canon, okCol := matchColumn(wp.Columns, col)
		if !okCol {
			return 404, "coluna não encontrada", nil
		}
		if len(wp.Columns) <= 1 {
			return 409, "é necessário manter pelo menos uma coluna", nil
		}
		var count int64
		if err := tx.Model(&store.WorkItem{}).Where("work_project_id = ? AND column = ?", wp.ID, canon).Count(&count).Error; err != nil {
			return 500, "erro interno", err
		}
		dest := strings.TrimSpace(req.RemoveColumn.MoveItemsTo)
		if count > 0 {
			destCanon, okDest := matchColumn(wp.Columns, dest)
			if !okDest || strings.EqualFold(destCanon, canon) {
				return 400, "move_items_to obrigatório para coluna com items", nil
			}
			if err := tx.Model(&store.WorkItem{}).
				Where("work_project_id = ? AND column = ?", wp.ID, canon).
				Update("column", destCanon).Error; err != nil {
				return 500, "erro interno", err
			}
		}
		next := make([]string, 0, len(wp.Columns)-1)
		for _, c := range wp.Columns {
			if strings.EqualFold(c, canon) {
				continue
			}
			next = append(next, c)
		}
		wp.Columns = next
	}
	return 0, "", nil
}

func columnPatchRequested(req patchWorkProjectRequest) bool {
	return req.Columns != nil || req.AddColumn != nil || req.RenameColumn != nil || req.RemoveColumn != nil
}
