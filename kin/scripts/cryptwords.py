#!/usr/bin/env python3
"""Generate kin/cryptwords.kin: the byte strings of B4's PDF output (D1300) --
job-setting names and values, embedded-file and encryption dictionary pieces,
and the Factur-X XMP extension schema (Factur-X 1.0 Annex, ZUGFeRD 2.x)."""
from pathlib import Path
import sys
SCHEMAS = ('<pdfaExtension:schemas xmlns:pdfaExtension="http://www.aiim.org/pdfa/ns/extension/" '
           'xmlns:pdfaSchema="http://www.aiim.org/pdfa/ns/schema#" '
           'xmlns:pdfaProperty="http://www.aiim.org/pdfa/ns/property#"><rdf:Bag>')
UA_LI = ('<rdf:li rdf:parseType="Resource"><pdfaSchema:schema>PDF/UA identification schema</pdfaSchema:schema>'
         '<pdfaSchema:namespaceURI>http://www.aiim.org/pdfua/ns/id/</pdfaSchema:namespaceURI>'
         '<pdfaSchema:prefix>pdfuaid</pdfaSchema:prefix><pdfaSchema:property><rdf:Seq>'
         '<rdf:li rdf:parseType="Resource"><pdfaProperty:name>part</pdfaProperty:name>'
         '<pdfaProperty:valueType>Integer</pdfaProperty:valueType><pdfaProperty:category>internal</pdfaProperty:category>'
         '<pdfaProperty:description>PDF/UA part identifier</pdfaProperty:description></rdf:li></rdf:Seq>'
         '</pdfaSchema:property></rdf:li>')
def fxprop(name, desc):
    return ('<rdf:li rdf:parseType="Resource"><pdfaProperty:name>%s</pdfaProperty:name>'
            '<pdfaProperty:valueType>Text</pdfaProperty:valueType><pdfaProperty:category>external</pdfaProperty:category>'
            '<pdfaProperty:description>%s</pdfaProperty:description></rdf:li>' % (name, desc))
FX_LI = ('<rdf:li rdf:parseType="Resource"><pdfaSchema:schema>Factur-X PDFA Extension Schema</pdfaSchema:schema>'
         '<pdfaSchema:namespaceURI>urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#</pdfaSchema:namespaceURI>'
         '<pdfaSchema:prefix>fx</pdfaSchema:prefix><pdfaSchema:property><rdf:Seq>'
         + fxprop('DocumentFileName', 'The name of the embedded XML document')
         + fxprop('DocumentType', 'The type of the hybrid document in capital letters, e.g. INVOICE or ORDER')
         + fxprop('Version', 'The actual version of the standard applying to the embedded XML document')
         + fxprop('ConformanceLevel', 'The conformance level of the embedded XML document')
         + '</rdf:Seq></pdfaSchema:property></rdf:li>')
WORDS = [
 # job settings (nome.pdfjob), in kind order
 ('set-encryption','encryption'), ('set-user-password','user-password'),
 ('set-owner-password','owner-password'), ('set-permissions','permissions'),
 ('set-factur-x','factur-x'), ('set-object-streams','object-streams'),
 # P6.6: a folded job's signature (sheets a gathering) and creep
 ('set-signature','signature'), ('set-creep','creep'), ('set-sheet-size','sheet-size'),
 ('none','none'), ('aes-256','aes-256'), ('on','on'), ('off','off'), ('all','all'),
 # permission words, in ISO 32000-2 Table 22 bit order 3,4,5,6,9,10,11,12
 ('perm-print','print'), ('perm-modify','modify'), ('perm-copy','copy'),
 ('perm-annotate','annotate'), ('perm-fill-forms','fill-forms'),
 ('perm-accessibility','accessibility'), ('perm-assemble','assemble'),
 ('perm-print-high','print-high'),
 # Factur-X conformance levels, in order
 ('fx-minimum','MINIMUM'), ('fx-basic-wl','BASIC WL'), ('fx-basic','BASIC'),
 ('fx-en16931','EN 16931'), ('fx-extended','EXTENDED'), ('fx-xrechnung','XRECHNUNG'),
 # AFRelationship names, ISO 32000-2 Table 43, in order
 ('rel-source','Source'), ('rel-data','Data'), ('rel-alternative','Alternative'),
 ('rel-supplement','Supplement'), ('rel-encrypted-payload','EncryptedPayload'),
 ('rel-form-data','FormData'), ('rel-schema','Schema'), ('rel-unspecified','Unspecified'),
 # the file names Factur-X and ZUGFeRD give the invoice
 ('invoice-factur-x','factur-x.xml'), ('invoice-xrechnung','xrechnung.xml'),
 ('invoice-zugferd','zugferd-invoice.xml'), ('invoice-zugferd-old','ZUGFeRD-invoice.xml'),
 ('octet-stream','application/octet-stream'),
 # embedded file streams and file specifications, ISO 32000-1 7.11
 ('ef-dict','<< /Type /EmbeddedFile /Subtype '), ('params','/Params << /Size '),
 ('checksum',' /CheckSum '), ('moddate',' /ModDate '),
 ('params-end',' >> /Length '), ('filter-end',' /Filter /FlateDecode >>\n'),
 ('fs-dict','<< /Type /Filespec /F '), ('uf',' /UF '), ('ef-key',' /EF << /F '),
 ('ef-uf',' /UF '), ('ef-end',' >>'), ('desc',' /Desc '), ('afrel',' /AFRelationship /'),
 ('dict-end',' >>\n'), ('names',' /Names << /EmbeddedFiles << /Names ['),
 ('names-end',' ] >> >> /AF ['), ('af-end',' ] '),
 # the standard security handler, revision 6, ISO 32000-2 7.6.4
 ('encrypt-dict','<< /Filter /Standard /V 5 /R 6 /Length 256 /CF << /StdCF << /AuthEvent /DocOpen /CFM /AESV3 /Length 32 >> >> /StmF /StdCF /StrF /StdCF /O '),
 ('enc-u',' /U '), ('enc-oe',' /OE '), ('enc-ue',' /UE '), ('enc-p',' /P '),
 ('enc-perms',' /Perms '), ('enc-end',' /EncryptMetadata true >>\n'),
 ('encrypt-key',' /Encrypt '), ('id-key',' /ID ['), ('id-end','] '),
 ('extensions',' /Extensions << /ADBE << /BaseVersion /1.7 /ExtensionLevel 8 >> >> '),
 ('length-name','/Length'), ('stream-kw','stream'), ('stream-tail','\nendstream\nendobj\n'),
 ('objstm','<< /Type /ObjStm /N '),
 # PDF/A-1's CIDSet (ISO 19005-1 6.3.5) and its classic trailer's close
 ('cidset-key','/CIDSet '), ('trailer-end',' >>\n'),
 # PDF 1.4's standard structure types lack THead/TBody/TFoot (PDF 1.5): A-1 maps them
 ('rolemap-a1',' /RoleMap << /THead /Div /TBody /Div /TFoot /Div >>'),
 # XMP (nome.pdfprofile's packet): the extension-schema bag and Factur-X's properties
 ('xmp-schemas-start', SCHEMAS), ('xmp-ua-li', UA_LI), ('xmp-fx-li', FX_LI),
 ('xmp-schemas-end','</rdf:Bag></pdfaExtension:schemas>'),
 ('xmp-fx-start','</rdf:Description><rdf:Description rdf:about="" xmlns:fx="urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#"><fx:DocumentType>INVOICE</fx:DocumentType><fx:DocumentFileName>'),
 ('xmp-fx-version','</fx:DocumentFileName><fx:Version>1.0</fx:Version><fx:ConformanceLevel>'),
 ('xmp-fx-end','</fx:ConformanceLevel>'),
]
lines=[';; Generated by kin/scripts/cryptwords.py (D1300) -- do not edit.',
 '(ns nome.cryptwords',
 '  (:require [nome.lang :refer [I32 Cells Blob]]',
 '            [nome.port :refer [cells-push cells-at cells-len blob-len blob-u8]]',
 '            [kin.lang :refer [defdata defn return let set while if do + - < > <= >= == != and]]))','']
allbytes=bytearray();index=[]
for name,word in WORDS:
    b=word.encode(); index.extend((len(allbytes),len(b))); allbytes.extend(b)
for i,(name,_) in enumerate(WORDS): lines.append(f'(defn ^:pub ^I32 cw-{name} [] (return {i}))')
def data(name,vals,accessors):
    lines.append(f'(defdata ^:pub {name}\n  :emitter kin.lang/flat-array\n  :data [')
    lines.extend('    '+' '.join(map(str,vals[i:i+20])) for i in range(0,len(vals),20))
    lines.append('  ]\n  :accessors '+accessors+')\n')
data('cw-bytes',list(allbytes),'{^I32 cw-byte [^I32 ignored ^I32 i]}')
data('cw-index',index,'{^I32 cw-index-at [^I32 ignored ^I32 i]}')
lines.append('''(defn ^:pub ^I32 cw-start [^I32 word] (return (cw-index-at 0 (+ word word))))
(defn ^:pub ^I32 cw-size [^I32 word] (return (cw-index-at 0 (+ (+ word word) 1))))
(defn ^:pub ^I32 cw-write [^:mut ^Cells out ^I32 word]
  (let [^I32 at (cw-start word) ^I32 n (cw-size word) ^:mut ^I32 i 0]
    (while (< i n)
      (do (cells-push out (cw-byte 0 (+ at i))) (set i (+ i 1)))))
  (return 0))
(defn ^:pub ^I32 cw-cells [^Cells text ^I32 at ^I32 n ^I32 word]
  (if (!= n (cw-size word)) (return 0))
  (let [^I32 start (cw-start word) ^:mut ^I32 i 0]
    (while (< i n)
      (do (if (!= (cells-at text (+ at i)) (cw-byte 0 (+ start i))) (return 0))
          (set i (+ i 1)))))
  (return 1))
(defn ^:pub ^I32 cw-blob [^Blob text ^I32 word]
  (if (!= (blob-len text) (cw-size word)) (return 0))
  (let [^I32 start (cw-start word) ^:mut ^I32 i 0]
    (while (< i (blob-len text))
      (do (if (!= (blob-u8 text i) (cw-byte 0 (+ start i))) (return 0))
          (set i (+ i 1)))))
  (return 1))''')
text='\n'.join(lines)+'\n'
print(text,end='') if '--stdout' in sys.argv else Path('kin/cryptwords.kin').write_text(text)
