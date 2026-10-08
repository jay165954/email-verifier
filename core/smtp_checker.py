"""
Real-Time SMTP Handshake & Catch-All Verification Module.
Performs RFC 5321 HELO -> MAIL FROM -> RCPT TO verification without sending actual messages.
Gracefully detects and handles ISP Port 25 restrictions.
"""

import socket
import secrets
import asyncio
from typing import Dict, Any, Optional


class SMTPChecker:
    def __init__(self, timeout: float = 6.0, sender_email: str = "verify@verifypro.io", helo_host: str = "mail.verifypro.io"):
        self.timeout = timeout
        self.sender_email = sender_email
        self.helo_host = helo_host

    def _read_smtp_response(self, sock: socket.socket) -> tuple[int, str]:
        """Read a multiline SMTP response and return (code, message)."""
        response_lines = []
        code = 0
        while True:
            line = b""
            while not line.endswith(b"\n"):
                chunk = sock.recv(1)
                if not chunk:
                    break
                line += chunk
            decoded_line = line.decode("utf-8", errors="ignore").strip()
            if not decoded_line:
                break
            response_lines.append(decoded_line)
            # SMTP format: "250-text" (multiline) vs "250 text" (final line)
            if len(decoded_line) >= 3 and decoded_line[:3].isdigit():
                code = int(decoded_line[:3])
                if len(decoded_line) == 3 or decoded_line[3] != '-':
                    break
            else:
                break
        return code, " ".join(response_lines)

    def _sync_smtp_check(self, mx_host: str, target_email: str) -> Dict[str, Any]:
        """Synchronous socket-based SMTP handshake and catch-all detection."""
        domain = target_email.split("@")[-1].lower()
        result: Dict[str, Any] = {
            "smtp_checked": False,
            "smtp_connected": False,
            "port_25_blocked": False,
            "mailbox_exists": None,
            "is_catch_all": False,
            "smtp_code": None,
            "smtp_message": "",
            "diagnostic": ""
        }

        sock = None
        try:
            sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            sock.settimeout(self.timeout)
            
            # 1. Connect to port 25
            sock.connect((mx_host, 25))
            result["smtp_connected"] = True
            
            # Read greeting
            code, msg = self._read_smtp_response(sock)
            if code not in (220, 200):
                result["diagnostic"] = f"Unexpected greeting from {mx_host}: {code} {msg}"
                return result

            # 2. Send EHLO
            sock.sendall(f"EHLO {self.helo_host}\r\n".encode("utf-8"))
            code, msg = self._read_smtp_response(sock)
            if code not in (250, 200):
                # Fallback to HELO
                sock.sendall(f"HELO {self.helo_host}\r\n".encode("utf-8"))
                code, msg = self._read_smtp_response(sock)
                if code not in (250, 200):
                    result["diagnostic"] = f"HELO rejected: {code} {msg}"
                    return result

            # 3. Send MAIL FROM
            sock.sendall(f"MAIL FROM:<{self.sender_email}>\r\n".encode("utf-8"))
            code, msg = self._read_smtp_response(sock)
            if code not in (250, 200):
                result["diagnostic"] = f"MAIL FROM rejected: {code} {msg}"
                return result

            # 4. Check for Catch-All first (test a random bogus address)
            bogus_user = f"verify_bogus_{secrets.token_hex(6)}"
            sock.sendall(f"RCPT TO:<{bogus_user}@{domain}>\r\n".encode("utf-8"))
            bogus_code, _ = self._read_smtp_response(sock)
            if bogus_code == 250:
                result["is_catch_all"] = True

            # 5. Send RCPT TO for the actual target email
            sock.sendall(f"RCPT TO:<{target_email}>\r\n".encode("utf-8"))
            code, msg = self._read_smtp_response(sock)
            
            result["smtp_checked"] = True
            result["smtp_code"] = code
            result["smtp_message"] = msg

            if code == 250:
                result["mailbox_exists"] = True
                result["diagnostic"] = "Mailbox exists and actively accepts emails."
            elif code in (550, 551, 552, 553, 554, 501, 511):
                result["mailbox_exists"] = False
                result["diagnostic"] = f"Mailbox not found on server ({code}: {msg})."
            elif code in (450, 451, 452):
                result["mailbox_exists"] = None
                result["diagnostic"] = f"Mailbox rate-limited or greylisted ({code}: {msg})."
            else:
                result["mailbox_exists"] = None
                result["diagnostic"] = f"Server returned code {code}: {msg}"

            # 6. Polite QUIT
            try:
                sock.sendall(b"QUIT\r\n")
                self._read_smtp_response(sock)
            except Exception:
                pass

        except (socket.timeout, TimeoutError):
            result["port_25_blocked"] = True
            result["diagnostic"] = "Port 25 connection timed out (likely restricted by local ISP/firewall)."
        except (ConnectionRefusedError, OSError) as e:
            err_msg = str(e)
            result["port_25_blocked"] = True
            result["diagnostic"] = f"Connection error on Port 25 ({err_msg}). Fallback to DNS & heuristics."
        except Exception as e:
            result["diagnostic"] = f"SMTP inspection error: {str(e)}"
        finally:
            if sock:
                try:
                    sock.close()
                except Exception:
                    pass

        return result

    async def verify_mailbox(self, mx_host: str, target_email: str) -> Dict[str, Any]:
        """Asynchronously verify target email against MX host."""
        loop = asyncio.get_running_loop()
        return await loop.run_in_executor(None, self._sync_smtp_check, mx_host, target_email)
