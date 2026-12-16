# Real-size ranking fixtures (invented data)

The frozen ranking fixtures (`internal/eval/testdata/ranking`), lengthened to the size the service really sends:

- every posting is cut at the production 700-rune summary and padded with role-neutral company, process and benefit sentences, in the posting's own language;
- every persona is filled out to 14-22 skills;
- the personas, the postings' roles and the hand labels are the frozen ones. Everything is invented; no real company, posting or person.

Why they exist (v1-12): the small fixtures understated a real ranking's input by about 45% (a user message of 13.5-15.6k characters against 29.5-31k here), so the live eval showed about 20 s a call where a real ranking took about 30 s.

The live eval gives every job in both sets what a stored job carries: a company (`Empresa <ID>`), `eligible` and the real parser's facts (skills, languages, salary), so the prompt is production-shaped. This applies to the old fixtures too.

```
make eval-live MODELS=openai/gpt-6-luna BUDGET_USD=1 FIXTURES=internal/evallive/testdata/realsize EFFORT=none
go run ./internal/evallive -data ./data-sample -fixtures internal/evallive/testdata/realsize \
  -models openai/gpt-6-luna -budget 1 -out .eval -effort none -repeats 3
```

Without `FIXTURES` the make target uses the small frozen set. `-effort` sets the reasoning effort of every call, `-short-caps` (measure only) halves the reason and concern caps, `-repeats` ranks each persona that many times. It spends real money: by hand only.
