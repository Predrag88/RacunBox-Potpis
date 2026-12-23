// Simulirana lična karta: fajlovi, PIN 1234 i RSA ključ napravljen za test.
#pragma once
#include "../../packaging/mac/kartica/kartica.h"
extern int lazna_provere, lazna_pogresno; // koliko je puta PIN poslat i koliko pogrešno
extern int lazna_delovi;                  // odgovori u delovima, kao kod T=0 čitača
void lazna_napravi(const char *key_pem, const char *cert_der);
void lazna_reset(void);
uint16_t lazna_send(void *ctx, const uint8_t *cmd, size_t cmd_len, uint8_t *out, size_t *out_len);
