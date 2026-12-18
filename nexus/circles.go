package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"unicode"
)

// Círculos: grupos de contactos (Trabajo, Familia, Tibia…). Son una lista cerrada:
// se eligen, no se escriben, y no puede haber dos con el mismo nombre normalizado
// (sin mayúsculas, acentos ni «s» final), para que «Judío» y «judios» sean uno solo.

type Circle struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Count int    `json:"count"`
}

var accentFold = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a",
	"é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i",
	"ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n", "ç", "c",
)

// circleKey normaliza un nombre para compararlo. Debe coincidir con circleKey() de app.js.
func circleKey(name string) string {
	s := accentFold.Replace(strings.ToLower(name))
	words := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, w := range words {
		if len(w) > 3 && strings.HasSuffix(w, "es") {
			w = strings.TrimSuffix(w, "es")
		} else if len(w) > 2 && strings.HasSuffix(w, "s") {
			w = strings.TrimSuffix(w, "s")
		}
		words[i] = w
	}
	return strings.Join(words, " ")
}

func loadCircles(q queryer) ([]Circle, error) {
	rows, err := q.Query(`SELECT c.id, c.name, c.color,
		(SELECT COUNT(*) FROM entity_circles ec JOIN entities e ON e.id=ec.entity_id AND e.deleted_at=''
		 WHERE ec.circle_id=c.id)
		FROM circles c ORDER BY c.sort, c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Circle{}
	for rows.Next() {
		var c Circle
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// circleMembership devuelve entity_id → ids de sus círculos.
func circleMembership(q queryer) (map[int64][]int64, error) {
	rows, err := q.Query("SELECT entity_id, circle_id FROM entity_circles ORDER BY circle_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64][]int64{}
	for rows.Next() {
		var e, c int64
		if err := rows.Scan(&e, &c); err != nil {
			return nil, err
		}
		m[e] = append(m[e], c)
	}
	return m, rows.Err()
}

func entityCircles(q queryer, id int64) ([]int64, error) {
	rows, err := q.Query("SELECT circle_id FROM entity_circles WHERE entity_id=? ORDER BY circle_id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var c int64
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// setEntityCircles reemplaza los círculos de un registro (ignora ids que no existen).
func setEntityCircles(tx *sql.Tx, id int64, circles []int64) error {
	if _, err := tx.Exec("DELETE FROM entity_circles WHERE entity_id=?", id); err != nil {
		return err
	}
	for _, c := range circles {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO entity_circles(entity_id,circle_id)
			SELECT ?, id FROM circles WHERE id=?`, id, c); err != nil {
			return err
		}
	}
	return nil
}

var errCircleExists = errors.New("círculo repetido")

// checkCircleName valida el nombre y devuelve el círculo existente que choca con él (si hay).
func checkCircleName(name string, except int64) (string, error) {
	if name == "" || len([]rune(name)) > 40 {
		return "", errors.New("el nombre debe tener entre 1 y 40 letras")
	}
	key := circleKey(name)
	if key == "" {
		return "", errors.New("el nombre necesita al menos una letra o número")
	}
	rows, err := db.Query("SELECT id, name FROM circles")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var n string
		if err := rows.Scan(&id, &n); err != nil {
			return "", err
		}
		if id != except && circleKey(n) == key {
			return n, errCircleExists
		}
	}
	return "", rows.Err()
}

func hCircleSave(w http.ResponseWriter, r *http.Request) {
	var in Circle
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if !hexColor.MatchString(in.Color) {
		in.Color = "#00f0ff"
	}
	id := pathID(r)
	if other, err := checkCircleName(in.Name, id); errors.Is(err, errCircleExists) {
		writeJSONStatus(w, http.StatusConflict, map[string]string{
			"error": "ya existe el círculo «" + other + "»", "existing": other})
		return
	} else if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if r.Method == http.MethodPost {
		res, err := db.Exec(`INSERT INTO circles(name,color,sort) VALUES(?,?,(SELECT COALESCE(MAX(sort),0)+1 FROM circles))`, in.Name, in.Color)
		if err != nil {
			serverErr(w, err)
			return
		}
		id, _ = res.LastInsertId()
	} else {
		res, err := db.Exec("UPDATE circles SET name=?, color=? WHERE id=?", in.Name, in.Color, id)
		if err != nil {
			serverErr(w, err)
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			jsonErr(w, http.StatusNotFound, "círculo no encontrado")
			return
		}
	}
	writeJSON(w, map[string]int64{"id": id})
}

// hCircleDelete quita el círculo; los contactos no se tocan, solo dejan de pertenecer a él.
func hCircleDelete(w http.ResponseWriter, r *http.Request) {
	if _, err := db.Exec("DELETE FROM circles WHERE id=?", pathID(r)); err != nil {
		serverErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// hCircleMerge pasa a todos los miembros de un círculo a otro y borra el primero.
func hCircleMerge(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Into int64 `json:"into"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	from := pathID(r)
	if from == in.Into || in.Into == 0 {
		jsonErr(w, http.StatusBadRequest, "elige otro círculo")
		return
	}
	tx, err := db.Begin()
	if err != nil {
		serverErr(w, err)
		return
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow("SELECT COUNT(*) FROM circles WHERE id IN (?,?)", from, in.Into).Scan(&n); err != nil || n != 2 {
		jsonErr(w, http.StatusNotFound, "círculo no encontrado")
		return
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO entity_circles(entity_id,circle_id)
		SELECT entity_id, ? FROM entity_circles WHERE circle_id=?`, in.Into, from); err != nil {
		serverErr(w, err)
		return
	}
	if _, err := tx.Exec("DELETE FROM circles WHERE id=?", from); err != nil {
		serverErr(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		serverErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// hCircleMembers agrega o quita varios contactos de un círculo de una vez.
func hCircleMembers(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs    []int64 `json:"ids"`
		Remove bool    `json:"remove"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	cid := pathID(r)
	tx, err := db.Begin()
	if err != nil {
		serverErr(w, err)
		return
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM circles WHERE id=?", cid).Scan(&exists); err != nil || exists == 0 {
		jsonErr(w, http.StatusNotFound, "círculo no encontrado")
		return
	}
	changed := 0
	for _, id := range in.IDs {
		var res sql.Result
		if in.Remove {
			res, err = tx.Exec("DELETE FROM entity_circles WHERE entity_id=? AND circle_id=?", id, cid)
		} else {
			res, err = tx.Exec(`INSERT OR IGNORE INTO entity_circles(entity_id,circle_id)
				SELECT id, ? FROM entities WHERE id=?`, cid, id)
		}
		if err != nil {
			serverErr(w, err)
			return
		}
		if k, _ := res.RowsAffected(); k > 0 {
			changed++
		}
	}
	if err := tx.Commit(); err != nil {
		serverErr(w, err)
		return
	}
	writeJSON(w, map[string]int{"changed": changed})
}
