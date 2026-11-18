# Factur-X fixture

`factur-x.xml` is a hand-written EN 16931 (Factur-X 1.0 / ZUGFeRD 2.x) CII
invoice for `bb engine`'s D1300 rows: one line, 20% VAT, IBAN payment. When
`mustang` is on PATH the engine validates the PDF that carries it (veraPDF and
the EN 16931 schematron); Mustang's XRechnung-CIUS notices (electronic
addresses, seller contact) are informational and expected.
