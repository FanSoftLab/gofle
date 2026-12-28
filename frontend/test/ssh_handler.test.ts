import { describe, expect, it } from 'vitest';
import { savedTLSMode } from '../src/ssh_handler';

describe('savedTLSMode', () => {
  it('never turns a saved FTP login without a mode into plain FTP', () => {
    expect(savedTLSMode({ protocol: 'ftp' })).toBe('explicit');
    expect(savedTLSMode({ protocol: 'ftp', tls_mode: '' })).toBe('explicit');
    expect(savedTLSMode({ protocol: 'ftp', tls_mode: 'none' })).toBe('none');
    expect(savedTLSMode({ protocol: 'ftp', tls_mode: 'implicit' })).toBe('implicit');
    expect(savedTLSMode({})).toBe('none');
  });
});
