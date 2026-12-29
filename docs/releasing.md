# Cutting a release

The version comes from the tag and nowhere else: pushing `v0.1.6` makes the
build stamp `0.1.6` into Cargo.toml, name the artefacts `Midad-0.1.6-Setup.exe`
and `midad-0.1.6-x64.msi`, and fail if either disagrees with the tag. Never edit
a version by hand.

1. Everything green on `main` for the commit you mean to ship.
2. `git tag v<version>` and push the tag. The tag build runs the whole pipeline
   on Windows: core tests, the page and network checks, the installer, the PE
   subsystem check, a model download and removal, and a transcription with the
   network off.
3. When the run is green the release exists with both files attached. Set the
   name (`Midad <version>`) and the notes, which are written for the person who
   downloads it, not for us: what changed, what he will see, and anything he has
   to do.

   The notes cover everything fixed on `main` since the last tag, including the
   small cosmetic ones. 0.1.6 shipped with a model download bar that stopped at
   99 per cent and then flipped to done; the fix (`setFinal`) went in hours
   after the tag, so the release notes do not mention it and the only way to know
   is to see it. 0.1.7's notes say it: found, fixed, gone.

## When the build passes and the publish step fails

This has happened: the whole pipeline succeeded, the release was created, the exe
uploaded, and the msi upload came back as a GitHub 500 five minutes later. The
build was fine; the upload was not.

Do not re-run the job. A re-run buys a green tick and risks clobbering a
complete, correct release. Recover instead, which takes minutes:

1. Download the run's artifact:
   `GET /repos/Bilalmesk/midad/actions/artifacts/<artifact id>/zip`. The id is in
   the run's log on the upload-artifact step.
2. Check the files inside are the ones that were built - the sizes should match
   what the log printed - and that the files already on the release match the
   same bytes.
3. Upload what the failed step did not:
   `POST https://uploads.github.com/repos/Bilalmesk/midad/releases/<release id>/assets?name=<file>`
   with the file as the body and `Content-Type: application/octet-stream`.
4. Set the name and the notes, and publish the draft:
   `PATCH /repos/Bilalmesk/midad/releases/<release id>` with `draft: false`.
5. Say in the report that the run is red, which step failed, and why.

**A red tag run beside a published release means the publish step failed after
the build. The hashes are the check, not the tick.** Compare the sha256 the API
reports for each asset with the sha256 of the same file inside the run's
artifact; if they match, the release is the build. That is the sentence that
stops this being re-litigated a month later.

## Two rules this repository has already paid for

**Assert on the signal that cannot mean anything else.** The model-download
check once required a progress value between 1 and 99, and stopped reading at
the first result line. Both were true for a while and then stopped being true:
on a fast runner the whole 78 MB arrives inside the first 200 ms window, so the
only line was the one that says zero, and the check failed on identical code that
had passed an hour earlier. It now waits for percent 100, which the core sends
after the file is renamed into place and which cannot arrive early. If the only
signal available is also true of the wrong state, the check is measuring the
clock, not the code.

**Stage by name, and read `git status --porcelain` before any commit that does
not.** A 9.7 MB Linux build of the core, `core/midad`, sat in the tree and
reached a commit through `git commit -a`; the ignore list already had
`midad-core` and `midad-core.exe`, and the third name slipped through anyway,
because a list you have to remember to extend is not a guard. The ignore entry is
there now as well, but the guard is reading the status before committing.
