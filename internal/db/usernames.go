package db

import (
	"database/sql"
	"strconv"
	"strings"
	"unicode"
)

func init() { goSteps[10] = fixUsernames }

var translit = map[rune]string{
	'å': "a", 'ä': "a", 'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'æ': "ae",
	'ö': "o", 'ø': "o", 'ó': "o", 'ò': "o", 'ô': "o", 'õ': "o",
	'é': "e", 'è': "e", 'ê': "e", 'ë': "e", 'ü': "u", 'ú': "u", 'ù': "u", 'û': "u",
	'í': "i", 'ì': "i", 'î': "i", 'ï': "i", 'ç': "c", 'ñ': "n", 'ß': "ss",
}

// usernameBase turns a display name into a username stem: lowercase, common
// accented letters transliterated, spaces to dots, anything else dropped.
func usernameBase(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		case translit[r] != "":
			b.WriteString(translit[r])
		case unicode.IsSpace(r):
			b.WriteByte('.')
		}
	}
	s := strings.Trim(b.String(), "._-")
	if len(s) > 32 {
		s = s[:32]
	}
	return s
}

// fixUsernames gives every existing user a unique username derived from the
// display name ("Malin" -> "malin", "Ann-Sofie Ås" -> "ann-sofie.as"). Short
// or empty results are padded; clashes get a number.
func fixUsernames(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT id, name FROM users ORDER BY id`)
	if err != nil {
		return err
	}
	type user struct {
		id   int64
		name string
	}
	var users []user
	for rows.Next() {
		var u user
		if err := rows.Scan(&u.id, &u.name); err != nil {
			rows.Close()
			return err
		}
		users = append(users, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, u := range users {
		base := usernameBase(u.name)
		if base == "" {
			base = "user"
		}
		for len(base) < 3 {
			base += "1"
		}
		name := base
		for n := 2; taken[name]; n++ {
			suf := strconv.Itoa(n)
			stem := base
			if len(stem)+len(suf) > 32 {
				stem = stem[:32-len(suf)]
			}
			name = stem + suf
		}
		taken[name] = true
		if _, err := tx.Exec(`UPDATE users SET username = ? WHERE id = ?`, name, u.id); err != nil {
			return err
		}
	}
	return nil
}
