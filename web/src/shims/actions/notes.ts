// Dibuat otomatis dari app/actions/notes.ts: setiap fungsi memanggil aksi yang sama di server Go.
import { callAction } from "@/runtime/actions";
export type NoteState = { error?: string; ok?: string } | undefined;

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const saveNote = (...args: any[]): Promise<any> => callAction("notes.saveNote", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const deleteNote = (...args: any[]): Promise<any> => callAction("notes.deleteNote", args);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const togglePin = (...args: any[]): Promise<any> => callAction("notes.togglePin", args);
