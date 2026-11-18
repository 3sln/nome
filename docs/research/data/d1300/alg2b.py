import hashlib, subprocess, sys
def aes128cbc(key, iv, data):
    return subprocess.run(['openssl','enc','-aes-128-cbc','-nopad','-K',key.hex(),'-iv',iv.hex()],input=data,capture_output=True,check=True).stdout
def h(pw, salt, udata):
    k=hashlib.sha256(pw+salt+udata).digest()
    i=0
    while True:
        k1=(pw+k+udata)*64
        e=aes128cbc(k[:16],k[16:32],k1)
        m=sum(e[:16])%3
        k=[hashlib.sha256,hashlib.sha384,hashlib.sha512][m](e).digest()
        i+=1
        if i>=64 and e[-1]<=i-32: break
    return k[:32]
pw=b'user'; salt=bytes(range(1,9))
print('user', h(pw,salt,b'').hex())
u=bytes((i*5+1)%256 for i in range(48))
print('owner', h(b'owner-secret',bytes(range(9,17)),u).hex())
print('empty', h(b'',bytes(8),b'').hex())
