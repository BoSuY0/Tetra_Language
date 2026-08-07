# WK-EXE-05 closed mutation corpus

recovery_worker.go is a standalone subprocess worker for the actual Go
sixteen-output pointer-last transaction. The harness executes every case in a
fresh private root. Exception cases exit with the closed code 23; crash cases
terminate their own process with SIGKILL. A separate recovery process then
proves one complete old or new generation and removes the transaction root.

generate_corpus.py is the sole corpus generator. It emits 51 exception
checkpoints, 33 precommit-death checkpoints, and one post-pointer-death
checkpoint in canonical order.
