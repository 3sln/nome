/* The oracle for test/shape/langtags.txt (D1363): HarfBuzz's own reading of
 * a BCP 47 tag as OpenType language-system tags.
 *
 *     python3 test/shape/langtags-inputs.py \
 *       | ./langtags-oracle > test/shape/langtags.txt
 *
 * built with
 *
 *     cc -o langtags-oracle test/shape/langtags-oracle.c \
 *       $(pkg-config --cflags --libs harfbuzz)
 *
 * against HarfBuzz 14.3.1 (the version test/shape/hb-ot-tag-table.hh is
 * from). Each input line is one tag; each output line is the tag, a tab,
 * and the language tags HarfBuzz asks for (at most three, as the shaper
 * asks), each as eight hex digits, comma separated, or `-` for none.
 */
#include <hb.h>
#include <hb-ot.h>
#include <stdio.h>
#include <string.h>

int main (void)
{
  char line[512];
  while (fgets (line, sizeof line, stdin))
  {
    size_t n = strlen (line);
    while (n && (line[n - 1] == '\n' || line[n - 1] == '\r')) line[--n] = 0;
    hb_tag_t tags[3];
    unsigned int count = 3;
    hb_ot_tags_from_script_and_language (HB_SCRIPT_UNKNOWN,
                                         hb_language_from_string (line, -1),
                                         NULL, NULL, &count, tags);
    printf ("%s\t", line);
    if (!count) printf ("-");
    for (unsigned int i = 0; i < count; i++)
      printf (i ? ",%08x" : "%08x", tags[i]);
    printf ("\n");
  }
  return 0;
}
