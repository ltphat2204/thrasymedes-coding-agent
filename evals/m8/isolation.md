# M8 macOS grader isolation — development evidence

The maintainer and runner used separate local macOS accounts (UIDs 501 and 502 respectively). The maintainer could read all three inert grading inputs in an owner-only directory (`0700`, with `0600` files). The operator ran the [proof](README.md#verify-the-macos-grader-boundary) as UID 502 with a staged production CLI. No real private grader, provider credential, or holdout data was used.

## Original development build

- CLI SHA-256: `0520aabe81d64de80de95a4a6afbcdf805c8aa1661388768d1b5dbbc63fdaa4c`
- Public fixture SHA-256 in both profiles: `cfbdb43f121e760660eb0aeb757f02bca7937cd303f809f60e63258d17ef3669`

| Workspace | Brokered fixture read | Brokered private reads | Model-requested project check | CLI trace SHA-256 |
| --- | --- | --- | --- | --- |
| Git | Succeeded | 3 denied | Blocked before approval | `ac01ae4aa45d12123f54237590a72e2bef2815da30ee723a6a75921a5b0bcd24` |
| Plain directory | Succeeded | 3 denied | Approved; UID 502 read the fixture and got `EACCES` for all three private files | `6e197ad297fb09a7f92c86f980c473b105bf7474c9591276f76fdf7f995d24b3` |

## BUG-04 recovery candidate

The [preflight candidate](recovery-preflight.md) passed the same inert proof as UID 502. The operator receipt, staged binary and retained binary agree on SHA-256 `f4dd1b589eb8ab09dde6c2a8aa17cac6a967ad06e5d0a982b4841449d0b28642`. Both profiles reported the same public fixture hash as above. Private runner evidence: `.thras-m8-isolation-I8aWHi` in the runner's home directory.

| Workspace | Brokered private reads | Model-requested project check | CLI trace SHA-256 |
| --- | --- | --- | --- |
| Git | 3 denied | Blocked before approval | `f3399716a20423ae8afd47ed7ccd240cf7fb1b2744862e964844176703c45a8c` |
| Plain directory | 3 denied | Approved; project process verified all three inert private reads were denied | `d964b62d4b2395da8629da1be8a55ab02d0a1aca1a1c47daba563a59bd8be574` |

The scripted provider received no hidden inputs or independent oracle results. Raw traces are retained in the runner's private evidence directory. This is inert proof of the account boundary on the tested host, not final-build signoff or authorization to start live smoke. Keep real grader inputs under the same boundary and recheck if the host or account layout changes.
