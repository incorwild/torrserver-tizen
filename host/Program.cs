using System;
using System.IO;
using System.Text;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Threading;
using System.Net;
using System.Net.Sockets;
using Tizen.Applications;

[assembly: System.Runtime.Versioning.TargetFramework("Tizen,Version=v4.0", FrameworkDisplayName="")]
[assembly: System.Reflection.AssemblyVersion("1.0.0.0")]

class Program : ServiceApplication
{
    static readonly object Gate = new object();
    static readonly List<string> Lines = new List<string>();
    static string LogPath;
    static string MemoryPath;

    static void Log(string value)
    {
        string line = DateTime.UtcNow.ToString("o") + " " + value;
        lock (Gate)
        {
            Lines.Add(line);
            if (Lines.Count > 200) Lines.RemoveAt(0);
            if (LogPath != null) try { File.AppendAllText(LogPath, line + "\n"); } catch { }
        }
    }

    static void Diagnostics()
    {
        try
        {
            var listener = new TcpListener(IPAddress.Any, 18091);
            listener.Start();
            Log("Diagnostic listener ready on 18091");
            while (true)
            {
                using (var client = listener.AcceptTcpClient())
                {
                    try
                    {
                        client.ReceiveTimeout = 2000;
                        using (var stream = client.GetStream())
                        {
                            byte[] request = new byte[2048];
                            stream.Read(request, 0, request.Length);
                            string text;
                            lock (Gate) text = string.Join("\n", Lines.ToArray()) + "\n";
                            if (LogPath != null) {
                                string folder = Path.GetDirectoryName(LogPath);
                                foreach(string name in new[]{"engine.log","native-runtime.log","memory-history.log","memory-history.prev"}) {
                                    string file = Path.Combine(folder,name);
                                    if (File.Exists(file)) {
                                        using(var input = new FileStream(file,FileMode.Open,FileAccess.Read,FileShare.ReadWrite)) {
                                            long count = Math.Min(input.Length,16384);
                                            input.Seek(-count,SeekOrigin.End);
                                            byte[] tail = new byte[(int)count];
                                            input.Read(tail,0,tail.Length);
                                            text += "\n--- " + name + " ---\n" + Encoding.UTF8.GetString(tail);
                                        }
                                    }
                                }
                                foreach(string line in File.ReadAllLines("/proc/self/status"))
                                    if(line.StartsWith("VmRSS:") || line.StartsWith("Threads:")) text += "\n"+line;
                            }
                            byte[] body = Encoding.UTF8.GetBytes(text);
                            byte[] head = Encoding.ASCII.GetBytes("HTTP/1.1 200 OK\r\nContent-Type: text/plain; charset=utf-8\r\nAccess-Control-Allow-Origin: *\r\nConnection: close\r\nContent-Length: " + body.Length + "\r\n\r\n");
                            stream.Write(head, 0, head.Length);
                            stream.Write(body, 0, body.Length);
                        }
                    }
                    catch (Exception e) { Log("Diagnostic request: " + e.Message); }
                }
            }
        }
        catch (Exception e) { Log("Diagnostic listener failed: " + e); }
    }

    protected override void OnCreate()
    {
        Log("OnCreate entered");
        try
        {
            base.OnCreate();
            string data = Application.Current.DirectoryInfo.Data;
            string resource = Application.Current.DirectoryInfo.Resource;
            LogPath = Path.Combine(data, "startup-diagnostic.txt");
            MemoryPath = Path.Combine(data, "memory-history.log");
            RecordMemory("start");
            new Thread(() => {
                while (true) { Thread.Sleep(30000); RecordMemory("periodic"); }
            }) { IsBackground = true }.Start();
            Log("Data=" + data + "; Resource=" + resource);
            Log("OS=" + Environment.OSVersion);
            Log("libc=" + Marshal.PtrToStringAnsi(GnuVersion()));
            try {
                foreach (string line in File.ReadAllLines("/proc/self/maps")) {
                    if (!line.Contains("libc-") && !line.Contains("libc.so")) continue;
                    Log("libc mapping: " + line);
                    string name = line.Substring(line.LastIndexOf(' ') + 1);
                    byte[] header = File.ReadAllBytes(name);
                    Log("ELF flags=0x" + BitConverter.ToUInt32(header,36).ToString("x"));
                    break;
                }
            } catch (Exception e) { Log("ELF check: " + e.Message); }
            int logFd = OpenFd(Path.Combine(data,"native-runtime.log"),1089,384);
            if (logFd >= 0) { Dup2(logFd,1); Dup2(logFd,2); CloseFd(logFd); }
            string library = "/opt/usr/apps/TorrTizen1/bin/libtorrserver.so";
            Log("Loading in-process TorrServer, bytes=" + new FileInfo(library).Length);
            AnonymousElf.Note = Log;
            string failure;
            byte[] bytes = File.ReadAllBytes(library);
            if (!AnonymousElf.Load(bytes,out failure)) {
                Log("Anonymous ELF rejected: " + failure);
                return;
            }
            bytes = null;
            GC.Collect();
            StartEngine(data);
        }
        catch (Exception e) { Log("STARTUP EXCEPTION: " + e); }
    }

    static void RecordMemory(string reason)
    {
        try {
            if (MemoryPath == null) return;
            string[] names = {"VmRSS:", "VmHWM:", "VmSize:", "Threads:"};
            var values = new List<string>();
            foreach (string line in File.ReadAllLines("/proc/self/status"))
                foreach (string name in names) if (line.StartsWith(name)) values.Add(line.Trim());
            foreach (string line in File.ReadAllLines("/proc/meminfo"))
                if (line.StartsWith("MemAvailable:") || line.StartsWith("MemFree:") || line.StartsWith("SwapFree:"))
                    values.Add(line.Trim());
            if (File.Exists(MemoryPath) && new FileInfo(MemoryPath).Length >= 65536) {
                string previous = Path.Combine(Path.GetDirectoryName(MemoryPath), "memory-history.prev");
                if (File.Exists(previous)) File.Delete(previous);
                File.Move(MemoryPath, previous);
            }
            File.AppendAllText(MemoryPath, DateTime.UtcNow.ToString("o") + " " + reason + " " + string.Join(" | ", values.ToArray()) + "\n");
        } catch (Exception e) { Log("Memory diagnostic: " + e.Message); }
    }

    protected override void OnLowMemory(LowMemoryEventArgs args)
    {
        Log("LOW MEMORY event: " + args);
        RecordMemory("low-memory");
        try { GC.Collect(); } catch (Exception e) { Log(e.Message); }
        base.OnLowMemory(args);
    }

    static void StartEngine(string data)
    {
        if (AnonymousElf.Resolve == null) return;
        try {
            Log("Calling ts_start");
            IntPtr entry = AnonymousElf.Resolve("ts_start");
            var start = (StartCall)Marshal.GetDelegateForFunctionPointer(entry,typeof(StartCall));
            IntPtr error = start(data);
            if (error != IntPtr.Zero) {
                Log("Engine startup returned: " + Marshal.PtrToStringAnsi(error));
                var free = (FreeCall)Marshal.GetDelegateForFunctionPointer(AnonymousElf.Resolve("ts_free"),typeof(FreeCall));
                free(error);
            } else Log("Engine startup returned success; verify HTTP 8090");
        } catch (Exception e) { Log("Engine call exception: " + e); }
    }

    protected override void OnAppControlReceived(AppControlReceivedEventArgs args)
    {
        base.OnAppControlReceived(args);
        StartEngine(Application.Current.DirectoryInfo.Data);
    }

    [UnmanagedFunctionPointer(CallingConvention.Cdecl)] delegate IntPtr StartCall(string data);
    [UnmanagedFunctionPointer(CallingConvention.Cdecl)] delegate void FreeCall(IntPtr value);
    [DllImport("libc.so.6",EntryPoint="open",SetLastError=true)] static extern int OpenFd(string path,int flags,int mode);
    [DllImport("libc.so.6",EntryPoint="dup2")] static extern int Dup2(int a,int b);
    [DllImport("libc.so.6",EntryPoint="close")] static extern int CloseFd(int fd);

    [UnmanagedFunctionPointer(CallingConvention.Cdecl)] delegate void StopCall();
    [DllImport("libc.so.6", EntryPoint="gnu_get_libc_version")]
    static extern IntPtr GnuVersion();

    protected override void OnTerminate()
    {
        Log("OnTerminate");
        try {
            if (AnonymousElf.Resolve != null) {
                var stop = (StopCall)Marshal.GetDelegateForFunctionPointer(AnonymousElf.Resolve("ts_stop"),typeof(StopCall));
                stop();
            }
        } catch (Exception e) { Log(e.Message); }
        base.OnTerminate();
    }

    static void Main(string[] args)
    {
        Log("Main entered; CLR=" + Environment.Version);
        AppDomain.CurrentDomain.UnhandledException += (s, e) => Log("Unhandled: " + e.ExceptionObject);
        var thread = new Thread(Diagnostics) { IsBackground = true };
        thread.Start();
        try
        {
            Log("Constructing ServiceApplication");
            var app = new Program();
            Log("Entering Run");
            app.Run(args);
            Log("Run returned");
        }
        catch (Exception e) { Log("MAIN EXCEPTION: " + e); Thread.Sleep(60000); }
    }
}
