//go:build windows

package core

import (
	"log"
	"net"
	"os"
	"strconv"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	afInet               = 2
	tcpTableOwnerPidAll  = 5
	tcpStateEstablished  = 5
	errorInsufficientBuf = 122
)

type mibTCPRowOwnerPid struct {
	State      uint32
	LocalAddr  uint32
	LocalPort  uint32
	RemoteAddr uint32
	RemotePort uint32
	OwningPid  uint32
}

var (
	iphlpapiDLL             = syscall.NewLazyDLL("iphlpapi.dll")
	getExtendedTcpTableProc = iphlpapiDLL.NewProc("GetExtendedTcpTable")

	rpcListenPort = func() uint16 {
		_, port, err := net.SplitHostPort(coreRPCAddr)
		if err != nil {
			return 0
		}
		value, err := strconv.Atoi(port)
		if err != nil || value < 1 || value > 65535 {
			return 0
		}
		return uint16(value)
	}()

	peerRejectLog sync.Once
)

func tcpOwnerTable() ([]mibTCPRowOwnerPid, error) {
	var size uint32
	ret, _, _ := getExtendedTcpTableProc.Call(0, uintptr(unsafe.Pointer(&size)), 0, afInet, tcpTableOwnerPidAll, 0)
	if ret != 0 && syscall.Errno(ret) != syscall.Errno(errorInsufficientBuf) {
		return nil, syscall.Errno(ret)
	}
	if size == 0 {
		return nil, syscall.EINVAL
	}
	for attempt := 0; attempt < 3; attempt++ {
		buf := make([]byte, size)
		ret, _, _ = getExtendedTcpTableProc.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(&size)),
			0, afInet, tcpTableOwnerPidAll, 0,
		)
		if ret == 0 {
			count := *(*uint32)(unsafe.Pointer(&buf[0]))
			rowSize := int(unsafe.Sizeof(mibTCPRowOwnerPid{}))
			raw := buf[4:]
			rows := make([]mibTCPRowOwnerPid, 0, count)
			for i := 0; i < int(count); i++ {
				offset := i * rowSize
				if offset+rowSize > len(raw) {
					break
				}
				rows = append(rows, *(*mibTCPRowOwnerPid)(unsafe.Pointer(&raw[offset])))
			}
			return rows, nil
		}
		if syscall.Errno(ret) != syscall.Errno(errorInsufficientBuf) {
			return nil, syscall.Errno(ret)
		}
	}
	return nil, syscall.EINVAL
}

func hostToNetShort(value uint32) uint16 {
	return uint16(value&0xFF)<<8 | uint16((value>>8)&0xFF)
}

func processImagePath(pid uint32) (string, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf[:size]), nil
}

func rejectPeer(format string, args ...interface{}) bool {
	peerRejectLog.Do(func() {
		log.Printf("[core] rpc peer rejected: "+format, args...)
	})
	return false
}

func ipv4ToNetUint32(ip net.IP) (uint32, bool) {
	v4 := ip.To4()
	if v4 == nil {
		return 0, false
	}
	return uint32(v4[0]) | uint32(v4[1])<<8 | uint32(v4[2])<<16 | uint32(v4[3])<<24, true
}

func peerProcessAllowed(conn net.Conn) bool {
	remote, ok := conn.RemoteAddr().(*net.TCPAddr)
	if !ok || remote == nil {
		return rejectPeer("non-TCP remote address %v", conn.RemoteAddr())
	}
	if rpcListenPort == 0 {
		return rejectPeer("invalid rpc listen port (remote=%v)", remote)
	}
	remoteIP, ok := ipv4ToNetUint32(remote.IP)
	if !ok {
		return rejectPeer("non-IPv4 remote address %v", remote)
	}
	local, ok := conn.LocalAddr().(*net.TCPAddr)
	if !ok || local == nil {
		return rejectPeer("non-TCP local address %v (remote=%v)", conn.LocalAddr(), remote)
	}
	localIP, ok := ipv4ToNetUint32(local.IP)
	if !ok {
		return rejectPeer("non-IPv4 local address %v (remote=%v)", local, remote)
	}
	rows, err := tcpOwnerTable()
	if err != nil {
		return rejectPeer("tcp owner table unavailable: %v (remote=%v)", err, remote)
	}
	clientPort := uint16(remote.Port)
	var pid uint32
	for _, row := range rows {
		if row.State != tcpStateEstablished {
			continue
		}
		if row.LocalAddr != remoteIP || row.RemoteAddr != localIP {
			continue
		}
		if hostToNetShort(row.LocalPort) == clientPort &&
			hostToNetShort(row.RemotePort) == rpcListenPort &&
			row.OwningPid != 0 {
			pid = row.OwningPid
			break
		}
	}
	if pid == 0 {
		return rejectPeer("no established TCP owner matched (remote=%v)", remote)
	}
	image, err := processImagePath(pid)
	if err != nil {
		return rejectPeer("pid=%d image lookup failed: %v (remote=%v)", pid, err, remote)
	}
	self, err := os.Executable()
	if err != nil {
		return rejectPeer("pid=%d self executable lookup failed: %v (remote=%v)", pid, err, remote)
	}
	if sameExecutable(image, self) {
		return true
	}
	return rejectPeer("pid=%d image=%q is not this executable (remote=%v)", pid, image, remote)
}
