# CV fixtures

Synthetic CVs for the CV privacy tests (ARCHITECTURE §18.2). The person does not exist: every name, email, phone, ID
number and link is made up (`example.com` / `example.dev` domains, invented ID numbers). They are deliberately full of
contact details (name, email, phone, address, links, DNI, RUT, CPF, CURP) and sensitive data (date of birth, age,
marital status, nationality, religion, health, photo), so a test can search the database and the logs for them.

- `cv_fixture.txt`, `cv_fixture.docx`, `cv_fixture.pdf`: the same text in the three accepted formats.
- `cv_scanned.pdf`: a valid PDF with no text, like a scanned CV; reading it gives `unreadable_cv`.

Never add a real person's CV here.
