package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// Categorías de notas: se guardan en settings como JSON [{name,color}].
// Cada nota (tabla events) guarda el nombre de su categoría en la columna kind.

type NoteCategory struct {
	Name  string `json:"name"`
	Color string `json:"color"`
	Count int    `json:"count,omitempty"`
}

const noteCategoriesKey = "note_categories"

var defaultNoteCategories = []NoteCategory{
	{Name: "General", Color: "#00f0ff"},
	{Name: "Salud", Color: "#ff2a6d"},
	{Name: "Gustos", Color: "#fcee0a"},
	{Name: "Regalos", Color: "#f99e1a"},
	{Name: "Historia", Color: "#2bff88"},
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type queryer interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

// loadNoteCategories lee la lista guardada (o la inicial) con cuántas notas tiene cada una.
func loadNoteCategories(q queryer) ([]NoteCategory, error) {
	cats := []NoteCategory{}
	var raw string
	err := q.QueryRow("SELECT value FROM settings WHERE key=?", noteCategoriesKey).Scan(&raw)
	if err == sql.ErrNoRows {
		cats = append(cats, defaultNoteCategories...)
	} else if err != nil {
		return nil, err
	} else if json.Unmarshal([]byte(raw), &cats) != nil || len(cats) == 0 {
		cats = append([]NoteCategory{}, defaultNoteCategories...)
	}
	rows, err := q.Query("SELECT kind, COUNT(*) FROM events GROUP BY kind")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		counts[k] = n
	}
	for i := range cats {
		cats[i].Count = counts[cats[i].Name]
	}
	return cats, rows.Err()
}

func saveNoteCategories(tx *sql.Tx, cats []NoteCategory) error {
	clean := make([]NoteCategory, len(cats))
	for i, c := range cats {
		clean[i] = NoteCategory{Name: c.Name, Color: c.Color}
	}
	b, _ := json.Marshal(clean)
	_, err := tx.Exec(`INSERT INTO settings(key,value) VALUES(?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, noteCategoriesKey, string(b))
	return err
}

// Campos de la antigua sección Médico que se conservan como campos (lo de emergencia).
var keepMedicalKeys = map[string]bool{"tipo_sangre": true, "alergias": true, "contacto_emergencia": true}

// migrateV3 crea las categorías de notas, reduce la sección «medico» de cada tipo a
// lo de emergencia y pasa lo que había en los demás campos médicos a una nota «Salud».
func migrateV3(tx *sql.Tx) error {
	cats := append([]NoteCategory{}, defaultNoteCategories...)
	known := map[string]bool{}
	for _, c := range cats {
		known[c.Name] = true
	}
	// Cualquier tipo de nota anterior que no sea una categoría inicial se vuelve categoría.
	rows, err := tx.Query("SELECT DISTINCT kind FROM events ORDER BY kind")
	if err != nil {
		return err
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		if k != "" && !known[k] {
			known[k] = true
			cats = append(cats, NoteCategory{Name: strings.ToUpper(k[:1]) + k[1:], Color: "#8a9bb0"})
			if _, err := tx.Exec("UPDATE events SET kind=? WHERE kind=?", cats[len(cats)-1].Name, k); err != nil {
				rows.Close()
				return err
			}
		}
	}
	rows.Close()
	if err := saveNoteCategories(tx, cats); err != nil {
		return err
	}

	type field struct{ key, label, typ string }
	type typeRow struct {
		id     int64
		schema string
	}
	var trs []typeRow
	rows, err = tx.Query("SELECT id, schema FROM types")
	if err != nil {
		return err
	}
	for rows.Next() {
		var t typeRow
		if err := rows.Scan(&t.id, &t.schema); err != nil {
			rows.Close()
			return err
		}
		trs = append(trs, t)
	}
	rows.Close()

	for _, t := range trs {
		var sch struct {
			Sections []map[string]any `json:"sections"`
		}
		if json.Unmarshal([]byte(t.schema), &sch) != nil {
			continue
		}
		var moved []field
		changed := false
		for _, sec := range sch.Sections {
			if sec["id"] != "medico" {
				continue
			}
			fields, _ := sec["fields"].([]any)
			kept := []any{}
			for _, f := range fields {
				fm, _ := f.(map[string]any)
				key, _ := fm["key"].(string)
				if keepMedicalKeys[key] {
					kept = append(kept, f)
					continue
				}
				label, _ := fm["label"].(string)
				typ, _ := fm["type"].(string)
				moved = append(moved, field{key, label, typ})
			}
			if len(moved) > 0 || sec["label"] == "Médico" {
				sec["fields"] = kept
				sec["label"] = "Emergencia"
				changed = true
			}
		}
		if !changed {
			continue
		}
		b, _ := json.Marshal(sch)
		if _, err := tx.Exec("UPDATE types SET schema=? WHERE id=?", string(b), t.id); err != nil {
			return err
		}
		if len(moved) == 0 {
			continue
		}

		type entRow struct {
			id   int64
			data string
		}
		var ers []entRow
		rows, err := tx.Query("SELECT id, data FROM entities WHERE type_id=?", t.id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var e entRow
			if err := rows.Scan(&e.id, &e.data); err != nil {
				rows.Close()
				return err
			}
			ers = append(ers, e)
		}
		rows.Close()

		for _, e := range ers {
			data := map[string]any{}
			if json.Unmarshal([]byte(e.data), &data) != nil {
				continue
			}
			var lines []string
			for _, f := range moved {
				v, ok := data[f.key]
				if !ok {
					continue
				}
				delete(data, f.key)
				s := strings.TrimSpace(fmt.Sprint(v))
				if b, isBool := v.(bool); isBool {
					if !b {
						continue
					}
					s = "Sí"
				}
				if s == "" || s == "<nil>" {
					continue
				}
				label := f.label
				if label == "" {
					label = f.key
				}
				lines = append(lines, label+": "+s)
			}
			if len(lines) == 0 {
				continue
			}
			nd, _ := json.Marshal(data)
			if _, err := tx.Exec("UPDATE entities SET data=? WHERE id=?", string(nd), e.id); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO events(entity_id,date,kind,title,body,created) VALUES(?,?,?,?,?,?)`,
				e.id, "", "Salud", "Datos médicos", strings.Join(lines, "\n"), now()); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---------- API ----------

func hNoteCategories(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Categories []NoteCategory     `json:"categories"`
		Renames    map[string]string `json:"renames"` // nombre anterior → nombre nuevo (también para las borradas)
	}
	if !readJSON(w, r, &in) {
		return
	}
	seen := map[string]bool{}
	cats := []NoteCategory{}
	for _, c := range in.Categories {
		c.Name = strings.TrimSpace(c.Name)
		if c.Name == "" {
			continue
		}
		key := strings.ToLower(c.Name)
		if seen[key] {
			jsonErr(w, http.StatusBadRequest, "hay dos categorías llamadas «"+c.Name+"»")
			return
		}
		seen[key] = true
		if !hexColor.MatchString(c.Color) {
			c.Color = "#8a9bb0"
		}
		cats = append(cats, c)
	}
	if len(cats) == 0 {
		jsonErr(w, http.StatusBadRequest, "debe quedar al menos una categoría")
		return
	}
	names := map[string]bool{}
	for _, c := range cats {
		names[c.Name] = true
	}
	tx, err := db.Begin()
	if err != nil {
		serverErr(w, err)
		return
	}
	defer tx.Rollback()
	// Primero a nombres temporales, para que intercambiar dos nombres no mezcle notas.
	i := 0
	tmp := map[string]string{}
	for from, to := range in.Renames {
		if from == to || !names[to] {
			continue
		}
		t := fmt.Sprintf("\x00tmp%d", i)
		i++
		tmp[t] = to
		if _, err := tx.Exec("UPDATE events SET kind=? WHERE kind=?", t, from); err != nil {
			serverErr(w, err)
			return
		}
	}
	for t, to := range tmp {
		if _, err := tx.Exec("UPDATE events SET kind=? WHERE kind=?", to, t); err != nil {
			serverErr(w, err)
			return
		}
	}
	// Notas cuya categoría ya no existe: a la primera de la lista.
	ph := strings.TrimSuffix(strings.Repeat("?,", len(cats)), ",")
	args := []any{cats[0].Name}
	for _, c := range cats {
		args = append(args, c.Name)
	}
	if _, err := tx.Exec("UPDATE events SET kind=? WHERE kind NOT IN ("+ph+")", args...); err != nil {
		serverErr(w, err)
		return
	}
	if err := saveNoteCategories(tx, cats); err != nil {
		serverErr(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		serverErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}
