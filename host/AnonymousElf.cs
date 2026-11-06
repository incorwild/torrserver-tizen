// Adapted from iqui27/nuvio-native-legacy tizen-tpk/NuvioTpk40/Program40.cs.
// Upstream license: GPL-3.0. See THIRD_PARTY.md for upstream source attribution.
// Restricted to ARM ELF32 REL; rejects TLS and unresolved strong imports.
using System;
using System.IO;
using System.Collections.Generic;
using System.Runtime.InteropServices;
static class AnonymousElf
{
    public static Action<string> Note;
    public static Func<string,IntPtr> Resolve;
    static IntPtr elfMap;
    static IntPtr startupArgs, startupName;
    [DllImport("libc.so.6",EntryPoint="getauxval")] static extern UIntPtr GetAux(UIntPtr key);
    static long elfSpan;
    static void Etapa(string s) { if (Note != null) Note(s); }
    [DllImport("libdl.so.2")] static extern IntPtr dlopen(string path,int flags);
    [DllImport("libdl.so.2")] static extern IntPtr dlsym(IntPtr h,string sym);
    [DllImport("libc.so.6",SetLastError=true)] static extern IntPtr mmap(IntPtr addr,IntPtr len,int prot,int flags,int fd,IntPtr off);
    [DllImport("libc.so.6",SetLastError=true)] static extern int mprotect(IntPtr addr,IntPtr len,int prot);
    [DllImport("libc.so.6",SetLastError=true)] static extern int munmap(IntPtr addr,IntPtr len);
    [DllImport("libc.so.6",EntryPoint="syscall",SetLastError=true)] static extern int syscall_cache(int n,IntPtr start,IntPtr end,int flags);
    [UnmanagedFunctionPointer(CallingConvention.Cdecl)] delegate void InitFn(int argc, IntPtr argv, IntPtr envp);
    const int RTLD_NOW=2,RTLD_GLOBAL=0x100;
    static readonly IntPtr RTLD_DEFAULT=IntPtr.Zero;
    const int PROT_READ=1,PROT_WRITE=2,PROT_EXEC=4,MAP_PRIVATE=2,MAP_ANONYMOUS=0x20,PAGE=4096,STB_WEAK=2;
    const uint PT_LOAD=1,PT_DYNAMIC=2,PT_TLS=7;
    const int ARM_NR_cacheflush=0xf0002;
    const int R_ARM_NONE=0,R_ARM_ABS32=2,R_ARM_GLOB_DAT=21,R_ARM_JUMP_SLOT=22,R_ARM_RELATIVE=23;
        public static bool Load(byte[] e, out string falha)
        {
            falha = null;
            if (e.Length < 52 || e[0] != 0x7F || e[1] != (byte)'E' || e[2] != (byte)'L' || e[3] != (byte)'F') { falha = "not an ELF file"; return false; }
            if (e[4] != 1) { falha = "not ELFCLASS32"; return false; }
            if (e[5] != 1) { falha = "not little-endian"; return false; }
            ushort machine = U16(e, 18);
            if (machine != 40) { falha = "e_machine=" + machine + ", expected 40 (ARM)"; return false; }

            uint phoff = U32(e, 28);
            ushort phentsize = U16(e, 42);
            ushort phnum = U16(e, 44);

            long minVa = long.MaxValue, maxVa = long.MinValue;
            uint dynVa = 0, dynOff = 0, dynSz = 0;
            for (int i = 0; i < phnum; i++)
            {
                int p = (int)(phoff + (uint)i * phentsize);
                uint ptype = U32(e, p);
                uint poff = U32(e, p + 4);
                uint pvaddr = U32(e, p + 8);
                uint pfilesz = U32(e, p + 16);
                uint pmemsz = U32(e, p + 20);
                if (ptype == PT_TLS)
                {
                    // Este carregador nao monta TLS de compilador (dtv, modulo,
                    // __tls_get_addr). Carregar assim mesmo = morrer no primeiro
                    // acesso a uma _Thread_local, longe daqui e sem mensagem.
                    falha = "the library has a PT_TLS segment (" + pmemsz + " bytes of thread-local storage); this loader cannot set up compiler TLS. Rebuild libtorrserver.so with the Tizen pthread TLS toolchain (docs/BUILD.md)";
                    return false;
                }
                if (ptype == PT_LOAD) { if (pvaddr < minVa) minVa = pvaddr; if (pvaddr + pmemsz > maxVa) maxVa = pvaddr + pmemsz; }
                else if (ptype == PT_DYNAMIC) { dynVa = pvaddr; dynOff = poff; dynSz = pfilesz; }
            }
            if (minVa == long.MaxValue) { falha = "no PT_LOAD segment"; return false; }
            if (dynVa == 0 || dynSz == 0) { falha = "no PT_DYNAMIC segment"; return false; }

            // Le a tabela dinamica AINDA NO ARQUIVO (offsets de arquivo), para
            // conferir tudo antes do mmap. So o que passar e mapeado.
            uint fSymtab = 0, fStrtab = 0, fHash = 0, fRel = 0, fRelsz = 0, fRelent = 8, fJmprel = 0, fPltrelsz = 0;
            var needed = new List<uint>();
            for (uint d = dynOff; d + 8 <= dynOff + dynSz; d += 8)
            {
                int tag = (int)U32(e, (int)d);
                uint val = U32(e, (int)d + 4);
                if (tag == 0) break;
                switch (tag)
                {
                    case 1: needed.Add(val); break;           // DT_NEEDED (indice em strtab)
                    case 4: fHash = val; break;               // DT_HASH
                    case 5: fStrtab = val; break;             // DT_STRTAB
                    case 6: fSymtab = val; break;             // DT_SYMTAB
                    case 17: fRel = val; break;               // DT_REL
                    case 18: fRelsz = val; break;             // DT_RELSZ
                    case 19: fRelent = val; break;            // DT_RELENT
                    case 23: fJmprel = val; break;            // DT_JMPREL
                    case 2: fPltrelsz = val; break;           // DT_PLTRELSZ
                }
            }
            if (fSymtab == 0 || fStrtab == 0) { falha = "no DT_SYMTAB/DT_STRTAB"; return false; }
            // DT_HASH e o unico jeito honesto de saber quantos simbolos ha no
            // dynsym (nchain). Sem ele o antigo chutava 4096 e lia alem da tabela.
            if (fHash == 0) { falha = "no DT_HASH (only GNU_HASH?); link libtorrserver.so with -Wl,--hash-style=both (scripts/build-arm.sh)"; return false; }
            // Nas .so do gcc os enderecos virtuais das tabelas dinamicas coincidem
            // com os offsets de arquivo do primeiro PT_LOAD (p_offset 0, p_vaddr
            // 0). Confere em vez de supor.
            if (!VaEmArquivo(e, phoff, phentsize, phnum, fSymtab, out int oSymtab) ||
                !VaEmArquivo(e, phoff, phentsize, phnum, fStrtab, out int oStrtab) ||
                !VaEmArquivo(e, phoff, phentsize, phnum, fHash, out int oHash))
            { falha = "dynamic tables outside any PT_LOAD"; return false; }
            int nchain = (int)U32(e, oHash + 4);
            if (nchain <= 0 || nchain > 1000000) { falha = "DT_HASH nchain=" + nchain + " is not plausible"; return false; }

            // Tipos de relocacao: tudo que nao se sabe aplicar recusa AGORA.
            var tipos = new SortedDictionary<int, int>();
            if (!ContaRelocs(e, phoff, phentsize, phnum, fRel, fRelsz, fRelent < 8 ? 8 : fRelent, tipos, out falha)) return false;
            if (!ContaRelocs(e, phoff, phentsize, phnum, fJmprel, fPltrelsz, 8, tipos, out falha)) return false;
            foreach (var kv in tipos)
            {
                int t = kv.Key;
                if (t == R_ARM_NONE || t == R_ARM_ABS32 || t == R_ARM_GLOB_DAT || t == R_ARM_JUMP_SLOT || t == R_ARM_RELATIVE) continue;
                string nomeT = t == 17 ? "R_ARM_TLS_DTPMOD32" : t == 18 ? "R_ARM_TLS_DTPOFF32" : t == 19 ? "R_ARM_TLS_TPOFF32" : ("type " + t);
                falha = "unsupported relocation " + nomeT + " (" + kv.Value + " entries); this loader applies only RELATIVE/ABS32/GLOB_DAT/JUMP_SLOT";
                return false;
            }

            // Externos so aparecem no dlsym(RTLD_DEFAULT) se a lib que os define
            // estiver carregada GLOBAL. Pre-carrega as NEEDED da propria .so
            // (libc, libm, libpthread, libdl, librt, libGLESv2...) e o EGL.
            var pre = new List<string> { "libc.so.6", "libm.so.6", "libpthread.so.0", "libdl.so.2", "librt.so.1" };
            foreach (var idx in needed) pre.Add(LeCStr(e, oStrtab + (int)idx));
            foreach (var lib in pre) if (!string.IsNullOrEmpty(lib)) dlopen(lib, RTLD_NOW | RTLD_GLOBAL);

            // Simbolos indefinidos NAO-FRACOS: todos tem de existir. Antes, um que
            // faltasse virava 0 em silencio e o app morria no primeiro uso.
            var faltam = new List<string>();
            for (int i = 1; i < nchain; i++)
            {
                int sym = oSymtab + i * 16;
                if (sym + 16 > e.Length) break;
                uint stName = U32(e, sym);
                byte stInfo = e[sym + 12];
                ushort stShndx = U16(e, sym + 14);
                if (stShndx != 0) continue;                    // definido aqui
                if ((stInfo >> 4) == STB_WEAK) continue;       // fraco: pode faltar
                string nome = LeCStr(e, oStrtab + (int)stName);
                if (string.IsNullOrEmpty(nome)) continue;
                if (dlsym(RTLD_DEFAULT, nome) == IntPtr.Zero) { faltam.Add(nome); if (faltam.Count >= 6) break; }
            }
            if (faltam.Count > 0) { falha = "undefined symbols not found on this TV: " + string.Join(", ", faltam); return false; }

            // Daqui em diante e o carregador de sempre.
            long baseVa = minVa & ~(long)(PAGE - 1);
            long span = ((maxVa - baseVa) + PAGE - 1) & ~(long)(PAGE - 1);

            IntPtr map = mmap(IntPtr.Zero, (IntPtr)span, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, IntPtr.Zero);
            if (map == (IntPtr)(-1) || map == IntPtr.Zero) { falha = "mmap(" + span + ") failed (errno=" + Marshal.GetLastWin32Error() + ")"; return false; }
            long delta = map.ToInt64() - baseVa;

            for (int i = 0; i < phnum; i++)
            {
                int p = (int)(phoff + (uint)i * phentsize);
                if (U32(e, p) != PT_LOAD) continue;
                uint poff = U32(e, p + 4);
                uint pvaddr = U32(e, p + 8);
                uint pfilesz = U32(e, p + 16);
                Marshal.Copy(e, (int)poff, (IntPtr)(delta + pvaddr), (int)pfilesz);
            }

            long dynAddr = delta + dynVa;
            long symtab = 0, strtab = 0, hash = 0;
            long rel = 0, relsz = 0, relent = 8;
            long jmprel = 0, pltrelsz = 0;
            long initArray = 0, initArraySz = 0, initFn = 0;
            for (long d = dynAddr; ; d += 8)
            {
                int tag = Marshal.ReadInt32((IntPtr)d);
                uint val = (uint)Marshal.ReadInt32((IntPtr)(d + 4));
                if (tag == 0) break;
                switch (tag)
                {
                    case 4: hash = delta + val; break;        // DT_HASH
                    case 5: strtab = delta + val; break;      // DT_STRTAB
                    case 6: symtab = delta + val; break;      // DT_SYMTAB
                    case 17: rel = delta + val; break;        // DT_REL
                    case 18: relsz = val; break;              // DT_RELSZ
                    case 19: relent = val; break;             // DT_RELENT
                    case 23: jmprel = delta + val; break;     // DT_JMPREL
                    case 2: pltrelsz = val; break;            // DT_PLTRELSZ
                    case 12: initFn = delta + val; break;     // DT_INIT
                    case 25: initArray = delta + val; break;  // DT_INIT_ARRAY
                    case 27: initArraySz = val; break;        // DT_INIT_ARRAYSZ
                }
            }
            if (symtab == 0 || strtab == 0 || hash == 0) { munmap(map, (IntPtr)span); falha = "dynamic table changed after mapping"; return false; }

            if (!RelocaBloco(rel, relsz, relent, symtab, strtab, delta, out falha) ||
                !RelocaBloco(jmprel, pltrelsz, 8, symtab, strtab, delta, out falha))
            { munmap(map, (IntPtr)span); return false; }

            for (int i = 0; i < phnum; i++)
            {
                int p = (int)(phoff + (uint)i * phentsize);
                if (U32(e, p) != PT_LOAD) continue;
                uint pvaddr = U32(e, p + 8);
                uint pmemsz = U32(e, p + 20);
                uint pflags = U32(e, p + 24);   // PF_X=1 PF_W=2 PF_R=4
                long segStart = (delta + pvaddr) & ~(long)(PAGE - 1);
                long segEnd = ((delta + pvaddr + pmemsz) + PAGE - 1) & ~(long)(PAGE - 1);
                int prot = ((pflags & 4) != 0 ? PROT_READ : 0) | ((pflags & 2) != 0 ? PROT_WRITE : 0) | ((pflags & 1) != 0 ? PROT_EXEC : 0);
                int rc = mprotect((IntPtr)segStart, (IntPtr)(segEnd - segStart), prot);
                if (rc != 0 && (pflags & 1) != 0)
                { munmap(map, (IntPtr)span); falha = "mprotect +EXEC denied (errno=" + Marshal.GetLastWin32Error() + ") -> UEP also blocks anonymous exec"; return false; }
            }
            try { syscall_cache(ARM_NR_cacheflush, map, (IntPtr)(map.ToInt64() + span), 0); } catch { }

            // Enderecos em 32 bits SEM sinal. Antes: `(uint)` punha -1 em
            // 4294967295, a guarda `!= -1` nunca pegava, e `(IntPtr)long`
            // acima de int.MaxValue lanca OverflowException num processo de
            // 32 bits — o laco morria ali e as inits seguintes nao rodavam
            // (sigmaboy19, 29/09, "dt-init threw OverflowException").
            // Agora: 0 e 0xFFFFFFFF sao sentinelas, endereco fora do mapa e
            // pulado (com nota), e cada init roda no seu proprio try.
            Etapa("begin dt-init");
            startupName = Marshal.StringToHGlobalAnsi("torrserver-tizen");
            startupArgs = Marshal.AllocHGlobal(64);
            for(int n=0;n<64;n+=4) Marshal.WriteInt32(startupArgs,n,0);
            Marshal.WriteIntPtr(startupArgs,0,startupName);
            Marshal.WriteInt32(startupArgs,12,6);
            Marshal.WriteInt32(startupArgs,16,PAGE);
            Marshal.WriteInt32(startupArgs,20,16);
            Marshal.WriteInt32(startupArgs,24,unchecked((int)GetAux((UIntPtr)16).ToUInt32()));
            Marshal.WriteInt32(startupArgs,28,26);
            Marshal.WriteInt32(startupArgs,32,unchecked((int)GetAux((UIntPtr)26).ToUInt32()));
            uint mapIni = unchecked((uint)map.ToInt32());
            uint mapFim = unchecked(mapIni + (uint)span);
            int inits = 0, pulados = 0;
            Func<uint, bool> noMapa = x => x >= mapIni && x < mapFim;
            Action<uint, string> roda = (fp, nome) =>
            {
                if (fp == 0 || fp == 0xFFFFFFFFu) return;
                if (!noMapa(fp)) { pulados++; Etapa("note dt-init " + nome + " fora da lib 0x" + fp.ToString("x8")); return; }
                try { Marshal.GetDelegateForFunctionPointer<InitFn>(new IntPtr(unchecked((int)fp)))(1,startupArgs,IntPtr.Add(startupArgs,8)); inits++; }
                catch (Exception ex) { /* init pode chamar GL antes do contexto; segue */ Etapa("note dt-init " + nome + " threw " + ex.GetType().Name + ": " + ex.Message); }
            };
            if (initFn != 0) roda(unchecked((uint)initFn), "DT_INIT");
            for (long a = 0; a < initArraySz; a += 4)
                roda(unchecked((uint)Marshal.ReadInt32(new IntPtr(unchecked((int)(uint)(initArray + a))))), "init_array[" + (a / 4) + "]");
            Etapa("ok dt-init " + inits + " rodaram, " + pulados + " fora da lib");

            // Liga NvLib.* pelo dynsym local. Guarda o mapa vivo antes, para o
            // Libera nao rodar se um simbolo faltar (mantemos evidencia).
            elfMap = map; elfSpan = span;
            Resolve = name => (IntPtr)ResolveLocal(name, symtab, strtab, hash, delta);
            return true;
        }

        // Endereco virtual -> offset de arquivo, pelo PT_LOAD que o contem.
        static bool VaEmArquivo(byte[] e, uint phoff, ushort phentsize, ushort phnum, uint va, out int off)
        {
            off = 0;
            for (int i = 0; i < phnum; i++)
            {
                int p = (int)(phoff + (uint)i * phentsize);
                if (U32(e, p) != PT_LOAD) continue;
                uint poff = U32(e, p + 4), pvaddr = U32(e, p + 8), pfilesz = U32(e, p + 16);
                if (va >= pvaddr && va < pvaddr + pfilesz) { off = (int)(poff + (va - pvaddr)); return off >= 0 && off < e.Length; }
            }
            return false;
        }

        // Conta os tipos de relocacao de uma tabela (ainda no arquivo).
        static bool ContaRelocs(byte[] e, uint phoff, ushort phentsize, ushort phnum, uint tabVa, uint tamBytes, uint ent,
                                SortedDictionary<int, int> tipos, out string falha)
        {
            falha = null;
            if (tabVa == 0 || tamBytes == 0) return true;
            if (!VaEmArquivo(e, phoff, phentsize, phnum, tabVa, out int off)) { falha = "relocation table outside any PT_LOAD"; return false; }
            if (off + (long)tamBytes > e.Length) { falha = "relocation table runs past end of file"; return false; }
            for (uint o = 0; o + 8 <= tamBytes; o += ent)
            {
                uint rInfo = U32(e, off + (int)o + 4);
                int type = (int)(rInfo & 0xff);
                tipos[type] = tipos.ContainsKey(type) ? tipos[type] + 1 : 1;
            }
            return true;
        }

        static bool RelocaBloco(long tabela, long tamBytes, long ent, long symtab, long strtab, long delta, out string falha)
        {
            falha = null;
            if (tabela == 0 || tamBytes == 0) return true;
            if (ent < 8) ent = 8;
            for (long o = 0; o < tamBytes; o += ent)
            {
                long r = tabela + o;
                uint rOffset = (uint)Marshal.ReadInt32((IntPtr)r);
                uint rInfo = (uint)Marshal.ReadInt32((IntPtr)(r + 4));
                int type = (int)(rInfo & 0xff);
                int symidx = (int)(rInfo >> 8);
                IntPtr where = (IntPtr)(delta + rOffset);
                switch (type)
                {
                    case R_ARM_NONE:
                        break;
                    case R_ARM_RELATIVE: // *where += B
                        Marshal.WriteInt32(where, (int)((uint)Marshal.ReadInt32(where) + (uint)delta));
                        break;
                    case R_ARM_ABS32:    // S + A
                    case R_ARM_GLOB_DAT: // S (+A)
                    {
                        if (!ResolveSimbolo(symidx, symtab, strtab, delta, out long s, out falha)) return false;
                        uint a = (uint)Marshal.ReadInt32(where);
                        Marshal.WriteInt32(where, (int)((uint)s + a));
                        break;
                    }
                    case R_ARM_JUMP_SLOT: // S
                    {
                        if (!ResolveSimbolo(symidx, symtab, strtab, delta, out long s, out falha)) return false;
                        Marshal.WriteInt32(where, (int)(uint)s);
                        break;
                    }
                    default:
                        falha = "unsupported relocation type " + type + " at offset 0x" + rOffset.ToString("x");
                        return false;
                }
            }
            return true;
        }

        // Endereco de um simbolo: definido aqui = base + valor; indefinido =
        // dlsym(RTLD_DEFAULT). Indefinido NAO-FRACO sem endereco e recusa.
        static bool ResolveSimbolo(int symidx, long symtab, long strtab, long delta, out long addr, out string falha)
        {
            falha = null;
            long sym = symtab + (long)symidx * 16;
            uint stName = (uint)Marshal.ReadInt32((IntPtr)sym);
            uint stValue = (uint)Marshal.ReadInt32((IntPtr)(sym + 4));
            byte stInfo = Marshal.ReadByte((IntPtr)(sym + 12));
            ushort stShndx = (ushort)Marshal.ReadInt16((IntPtr)(sym + 14));
            if (stShndx != 0) { addr = delta + stValue; return true; }   // definido aqui
            string nome = LeCStr(strtab + stName);
            if (string.IsNullOrEmpty(nome)) { addr = 0; return true; }
            IntPtr p = dlsym(RTLD_DEFAULT, nome);
            addr = p.ToInt64();
            if (addr == 0 && (stInfo >> 4) != STB_WEAK) { falha = "undefined symbol not found: " + nome; return false; }
            return true;                                 // 0 so para fraco
        }

        // Simbolo definido nesta .so, pelo dynsym (nchain do DT_HASH = tamanho).
        static long ResolveLocal(string nome, long symtab, long strtab, long hash, long delta)
        {
            int count = Marshal.ReadInt32((IntPtr)(hash + 4)); // nchain
            if (count <= 0 || count > 1000000) return 0;
            for (int i = 1; i < count; i++)
            {
                long sym = symtab + (long)i * 16;
                uint stName = (uint)Marshal.ReadInt32((IntPtr)sym);
                uint stValue = (uint)Marshal.ReadInt32((IntPtr)(sym + 4));
                ushort stShndx = (ushort)Marshal.ReadInt16((IntPtr)(sym + 14));
                if (stShndx == 0 || stValue == 0) continue;
                if (LeCStr(strtab + stName) == nome) return delta + stValue;
            }
            return 0;
        }

        static string LeCStr(long addr)
        {
            var sb = new System.Text.StringBuilder();
            for (int i = 0; i < 256; i++)
            {
                byte b = Marshal.ReadByte((IntPtr)(addr + i));
                if (b == 0) break;
                sb.Append((char)b);
            }
            return sb.ToString();
        }

        static string LeCStr(byte[] e, int off)
        {
            var sb = new System.Text.StringBuilder();
            for (int i = 0; i < 256 && off + i < e.Length; i++)
            {
                byte b = e[off + i];
                if (b == 0) break;
                sb.Append((char)b);
            }
            return sb.ToString();
        }

        static uint U32(byte[] b, int o) => (uint)(b[o] | (b[o + 1] << 8) | (b[o + 2] << 16) | (b[o + 3] << 24));
        static ushort U16(byte[] b, int o) => (ushort)(b[o] | (b[o + 1] << 8));

}
