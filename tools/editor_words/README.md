# Words of the editor grammars

The compiler has one table of words, `learn()` in
[words.t4](../../tetra-compiler/check/lexer.parts/words.t4). A row says whether a word is reserved
and what it declares or opens. `editor_words DIR` compares the grammars in `editors` with it:

- the TextMate grammar and the Tree-sitter query must name every word that has a meaning there;
- they may not name a word that the compiler does not know. Lists for Capsule files are exempt;
- the Tree-sitter rules must know every word that starts a declaration.

After a new word, run this from the root of the repository:

```sh
./tetra build -I tetra-compiler -I . -o /dev/shm/editor_words tools/editor_words/main.t4
/dev/shm/editor_words editors --write
```

It writes the words that no other list names into the generated list of each grammar. Move a word
to a better list by hand if it deserves another colour, and run the program again.

The test core runs the comparison as `editor_words`. The mistakes that it must notice are in
[editor_word_controls.case](../../testdata/selfhost/checks/editor_word_controls.case).
