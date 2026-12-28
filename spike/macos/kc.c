#include <Security/Security.h>
#include <stdio.h>
#include <string.h>
// usage: kc set VALUE | kc get | kc status PATH
int main(int argc, char **argv) {
  const char *svc = "homies-spike";
  SecKeychainSetUserInteractionAllowed(false);
  if (!strcmp(argv[1], "set")) {
    OSStatus r = SecKeychainAddGenericPassword(NULL, strlen(svc), svc, 1, "u", strlen(argv[2]), argv[2], NULL);
    printf("%d\n", (int)r);
    return r != 0;
  }
  if (!strcmp(argv[1], "status")) {
    SecKeychainRef k; SecKeychainStatus st = 0;
    SecKeychainOpen(argv[2], &k);
    OSStatus r = SecKeychainGetStatus(k, &st);
    printf("rc=%d unlocked=%d\n", (int)r, (st & kSecUnlockStateStatus) != 0);
    return 0;
  }
  UInt32 n = 0; void *p = 0;
  OSStatus r = SecKeychainFindGenericPassword(NULL, strlen(svc), svc, 1, "u", &n, &p, NULL);
  if (r) { printf("ERR%d\n", (int)r); return 1; }
  printf("%.*s\n", (int)n, (char *)p);
  return 0;
}
