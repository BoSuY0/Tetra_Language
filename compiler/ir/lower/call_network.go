package lower

import (
	"fmt"
	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
)

func (l *lowerer) lowerNetworkBuiltin(e *frontend.CallExpr, total int) (int, error) {
	switch e.Name {
	case "core.net_socket_tcp4":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: net_socket_tcp4 expects 1 argument slot",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_socket_tcp4",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_bind_tcp4_loopback":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: net_bind_tcp4_loopback expects 3 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_bind_tcp4_loopback",
				ArgSlots: 3,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_connect_tcp4_loopback":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: net_connect_tcp4_loopback expects 3 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_connect_tcp4_loopback",
				ArgSlots: 3,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_listen":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: net_listen expects 3 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_listen",
				ArgSlots: 3,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_accept4":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: net_accept4 expects 3 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_accept4",
				ArgSlots: 3,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_read":
		if total != 6 {
			return 0, fmt.Errorf(
				"%s: net_read expects 6 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_read",
				ArgSlots: 6,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_recv":
		if total != 6 {
			return 0, fmt.Errorf(
				"%s: net_recv expects 6 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_recv",
				ArgSlots: 6,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_write":
		if total != 6 {
			return 0, fmt.Errorf(
				"%s: net_write expects 6 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_write",
				ArgSlots: 6,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_send":
		if total != 6 {
			return 0, fmt.Errorf(
				"%s: net_send expects 6 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_send",
				ArgSlots: 6,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_epoll_create":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: net_epoll_create expects 1 argument slot",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_epoll_create",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_epoll_ctl_add_read":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: net_epoll_ctl_add_read expects 3 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_epoll_ctl_add_read",
				ArgSlots: 3,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_epoll_ctl_add_read_write":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: net_epoll_ctl_add_read_write expects 3 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_epoll_ctl_add_read_write",
				ArgSlots: 3,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_epoll_ctl_mod_read":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: net_epoll_ctl_mod_read expects 3 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_epoll_ctl_mod_read",
				ArgSlots: 3,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_epoll_ctl_mod_read_write":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: net_epoll_ctl_mod_read_write expects 3 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_epoll_ctl_mod_read_write",
				ArgSlots: 3,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_epoll_ctl_delete":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: net_epoll_ctl_delete expects 3 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_epoll_ctl_delete",
				ArgSlots: 3,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.wait_fd":
		if total != 4 {
			return 0, fmt.Errorf("%s: wait_fd expects four argument slots", frontend.FormatPos(e.At))
		}
		l.emit(ir.IRInstr{
			Kind: ir.IRCall, Name: runtimeabi.ActorWaitFDSymbol,
			ArgSlots: 4, RetSlots: 1, Pos: e.At,
		})
		return 1, nil
	case "core.net_epoll_wait_one":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: net_epoll_wait_one expects 3 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_epoll_wait_one",
				ArgSlots: 3,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_epoll_wait_one_into":
		if total != 5 {
			return 0, fmt.Errorf(
				"%s: net_epoll_wait_one_into expects 5 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_epoll_wait_one_into",
				ArgSlots: 5,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_set_nonblocking":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: net_set_nonblocking expects 2 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_set_nonblocking",
				ArgSlots: 2,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_set_reuseport":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: net_set_reuseport expects 2 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_set_reuseport",
				ArgSlots: 2,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_set_tcp_nodelay":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: net_set_tcp_nodelay expects 2 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_set_tcp_nodelay",
				ArgSlots: 2,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_close":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: net_close expects 2 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_net_close",
				ArgSlots: 2,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	default:
		return 0, fmt.Errorf("invalid network builtin %s", e.Name)
	}
}
