// Package network 实现了面向客户端的传输层。
//
// 传输格式（所有整数均采用大端序）：
//
//	TCP 帧：    | length uint32 | payload (length 字节) |
//	WebSocket： 一条二进制 WebSocket 消息 == 一个 payload
//
//	payload：   | msg_id uint32 | seq uint32 | body (protobuf) |
//
// msg_id 用于标识 body 的 protobuf 类型。seq 由客户端在发起请求时指定，
// 并在对应的响应中原样返回；服务端主动推送的消息使用 seq 0。

package network

import (
	"encoding/binary"
	"errors"
)

// HeaderSize 是 负载头的大小 (msg_id + seq)
const HeaderSize = 8

// 当没有配置参数的时候，默认一个包的大小为 DefaultMaxPacketSize （64KB）
const DefaultMaxPacketSize = 64 * 1024

// 当数据包小于头部大小时，返回 ErrShortPacket
var ErrShortPacket = errors.New("network: packet shorter than header")

// 数据包是与客户端交换的一个应用程序消息
type Packet struct {
	MsgID uint32
	Seq   uint32
	Body  []byte
}

// 编码将数据包序列化为有效载荷 （不包含 TCP 长度前缀）
func (p Packet) Encode() []byte {
	buf := make([]byte, HeaderSize+len(p.Body))
	binary.BigEndian.PutUint32(buf[0:4], p.MsgID)
	binary.BigEndian.PutUint32(buf[4:8], p.Seq)
	copy(buf[HeaderSize:], p.Body)
	return buf
}

// DecodePacket 函数用于解析有效载荷. 返回 Body 的别名是 b
func DecodePacket(b []byte) (Packet, error) {
	if len(b) < HeaderSize {
		return Packet{}, ErrShortPacket
	}
	return Packet{
		MsgID: binary.BigEndian.Uint32(b[0:4]),
		Seq:   binary.BigEndian.Uint32(b[4:8]),
		Body:  b[HeaderSize:],
	}, nil
}
