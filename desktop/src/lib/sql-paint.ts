// Paints SQL as HTML for the editor's highlight layer. One regex pass with
// the token kinds ordered so that comments and strings win over anything
// inside them — a keyword inside a string literal must stay string-coloured.
// Deliberately not a parser: it cannot know a keyword from an identifier by
// position, so `select` in `select_count` is fine (word boundary) but a
// column literally named "order" is painted as a keyword. Accepted; the
// alternative is a real tokenizer per dialect, which is what an editor
// library brings and what this file exists to avoid.

const KEYWORDS = new Set(
	`select from where and or not in is null as on join inner left right full outer cross
	group by order having limit offset union all distinct insert into values update set delete
	create table view index drop alter add column primary key foreign references default
	with recursive case when then else end exists between like ilike similar asc desc nulls
	first last returning using begin commit rollback transaction truncate cascade
	true false explain analyze verbose interval cast over partition window
	rows range unbounded preceding following current row filter lateral fetch next only
	any some array grant revoke if replace temp temporary unique check constraint`
		.split(/\s+/)
		.filter(Boolean)
);

const TOKEN =
	/(\/\*[\s\S]*?\*\/|--[^\n]*)|('(?:[^']|'')*'?)|(\$(\w*)\$[\s\S]*?\$\4\$)|(\b\d+(?:\.\d+)?\b)|("(?:[^"]|"")*")|(\b[a-zA-Z_]\w*\b)(\s*\()?/g;

function escape(s: string): string {
	return s.replace(/[&<>]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;' })[c] ?? c);
}

export function paint(sql: string): string {
	let out = '';
	let last = 0;
	for (const m of sql.matchAll(TOKEN)) {
		out += escape(sql.slice(last, m.index));
		last = m.index + m[0].length;

		const [whole, comment, str, dollar, , num, quoted, word, call] = m;
		if (comment) out += `<i class="c">${escape(comment)}</i>`;
		else if (str || dollar) out += `<i class="s">${escape(whole)}</i>`;
		else if (num) out += `<i class="n">${num}</i>`;
		else if (quoted) out += `<i class="q">${escape(quoted)}</i>`;
		else if (word && KEYWORDS.has(word.toLowerCase())) out += `<i class="k">${word}</i>${call ?? ''}`;
		else if (word && call) out += `<i class="f">${word}</i>${call}`;
		else out += escape(whole);
	}
	out += escape(sql.slice(last));
	// A trailing newline in the textarea adds a line; the pre must add it too
	// or the layers scroll out of step on the last line.
	return sql.endsWith('\n') ? out + ' ' : out;
}
