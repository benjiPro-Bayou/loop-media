import { Directory, File, Paths } from "expo-file-system";
import { Platform, Share } from "react-native";

/** Lets the user keep a text file: in a folder they pick on Android, through
 * the share sheet on iPhone. False when they backed out. The web build has
 * saveFile.web.ts. */
export async function saveFile(name: string, mimeType: string, text: string): Promise<boolean> {
  if (Platform.OS === "android") {
    let dir: Directory;
    try {
      dir = await Directory.pickDirectoryAsync();
    } catch {
      return false; // the picker was closed
    }
    dir.createFile(name, mimeType).write(text);
    return true;
  }
  const file = new File(Paths.cache, name);
  file.create({ overwrite: true });
  file.write(text);
  const shared = await Share.share({ url: file.uri });
  file.delete(); // it holds personal data
  return shared.action !== Share.dismissedAction;
}
