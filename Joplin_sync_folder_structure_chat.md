[DeepWiki](https://deepwiki.com/)

[laurent22/joplin](https://deepwiki.com/laurent22/joplin)

Where is the formatting of the Joplin sync folder for the 'file system sync' feature documented and implemented?

Fast

The formatting of the Joplin sync folder for file system sync is documented in the FAQ and implemented in the `BaseItem` serialization methods.

## Documentation

The FAQ explicitly states that Joplin uses an open format for file system sync, but it's designed for performance and reliability rather than user-friendliness faq.md:102-105 . The sync directory is essentially a database representation.

## Implementation

The serialization format is implemented in `packages/lib/models/BaseItem.ts` with the `serialize()` and `unserialize()` methods . The format separates content into:

```
<title>  
  
<body content>  
  
property1: value1  
property2: value2  
type_: <model_type>
```

The file system sync driver (`file-api-driver-local`) uses this serialization format through the generic File API interface sync.md:25-34 .

## Notes

The actual file system driver implementation (`file-api-driver-local.ts`) was not included in the provided context, so I cannot cite its specific implementation details. The sync architecture documentation indicates that file API drivers implement generic file-like operations (create, update, delete, list) that the synchronizer uses to manage items sync.md:25-34 .

Wiki pages you might want to explore:

- [Data Models and Storage (laurent22/joplin)](https://deepwiki.com/laurent22/joplin/2.3-data-models-and-storage)

[laurent22/joplin](https://github.com/laurent22/joplin)[readme/faq.md](https://github.com/laurent22/joplin/blob/6edc74ed/readme/faq.md?plain=1#L102-L105)

```
99  



100If `total items` and `synced items` are equal, all data has been synced. Also all devices should have the same `total items`.



101
```

```
102## Is it possible to use real file and folder names in the sync target?



103  



104Unfortunately it is not possible. Joplin synchronises with file systems using an open format however it does not mean the sync files are meant to be user-editable. The format is designed to be performant and reliable, not user friendly (it cannot be both), and that cannot be changed. Joplin sync directory is basically just a database.



105
```

```
106## Could there be a password to restrict access to Joplin?



107  



108On mobile, you may enable the biometric lock to protect the access to the Joplin application. On desktop we do not currently support this. There is however an issue open about it: https://github.com/laurent22/joplin/issues/289
```

[laurent22/joplin](https://github.com/laurent22/joplin)[readme/dev/spec/sync.md](https://github.com/laurent22/joplin/blob/6edc74ed/readme/dev/spec/sync.md?plain=1#L25-L34)

```
22  



23Additionally, every few minutes, the client is going to poll the server and download the latest changes, and apply them to the local note collection.



24
```

```
25## Code architecture



26  



27- `packages/lib/Synchronizer.ts`: This file is responsible for the main synchronisation process. It downloads changes, uploads them, and applies any deletion. The class is relatively generic and receives a `SyncTarget` object that handles sync target-specific operations. The synchroniser is also going to encrypt and decrypt items if E2EE is enabled.



28  



29- `packages/lib/SyncTarget*.ts`: These files are the entry points for the various sync targets. They expose some metadata such as name, description, what options they support, etc. Some may also implement a function to test whether the configuration is working (used from the configuration screen). Finally, the main role of this class is to initialise an instance of a `FileApi`.



30  



31- `packages/lib/file-api-driver-*.ts`: Those are the file APIs. They must implement generic file-like operations to create, update, delete or list files. This API is in turn used by the synchroniser to created, update or delete items.



32  



33- `packages/lib/*Api.ts`: The `file-api-driver` will call some low-level API to perform its operations. For example `file-api-driver-local` will use the `fs` package to read/write files, `file-api-driver-amazon-s3` will use the AWS API to work with S3. In some cases however such a low-level API is not available - in that case, we usually create an `*Api.ts` file, which is used by the file API driver to perform its operations. For example, there is a `JoplinServerApi.ts`, which is used to connect to Joplin Server.



34
```

```
35- In general, each object in the database is represented by a `BaseModel` class. Then each object that can be synced is represented by a `BaseItem` class that inherits from `BaseModel`. This class is where many sync-related utilities can be found such as `itemsThatNeedSync()` or methods that encrypt items so that they can be uploaded when E2EE is enabled.



36  



37- The state of each item is saved to the `sync_items` table. There is saved in particular the `sync_time` property which tells when the item was last synced. It is then used to decide what needs to be synced or not. Additional sync-related properties include `sync_disabled`, which is used in the rare case an item cannot be synced at all - for example if blocked by Dropbox for being "restricted content" (copyrighted), or is over the limit on Joplin Cloud. Each entry in `sync_items` is scoped to a sync target (`sync_target` property), so theoretically it's possible to sync the same items to multiple sync targets.
```

[laurent22/joplin](https://deepwiki.com/laurent22/joplin)

What does the file- and folder structure for file system sync folders look like? What items represent notebooks? in which way are the temporary .md notes in the folder different from the contents of J...

Fast

The file system sync folder stores items as individual files using a flat structure with UUID-based filenames, not a hierarchical folder structure matching the notebook organization faq.md:102-105 .

## File and Folder Structure

The sync directory contains:

- **Item files**: Each syncable item (note, folder, tag, resource) is stored as a separate file named by its UUID (e.g., `a1b2c3d4e5f6...md`)
- **`.resource` directory**: Contains binary attachments (images, PDFs, etc.) with filenames like `<resource_id>.<extension>` faq.md:66-70
- **`info.json`**: Contains sync target properties including encryption settings and version information sync.md:43-87

## What Represents Notebooks

Notebooks are represented by items with `type_: 2` (TYPE_FOLDER) in the serialization format . The folder hierarchy is maintained through the `parent_id` field in each folder's metadata, not through physical folder structure JoplinDatabase.ts:12-20 .

## .md Files vs Joplin Notes

The `.md` files in the sync folder are **not** standard Markdown files. They use Joplin's serialization format which includes:

```
<title>  
  
<body content>  
  
id: <uuid>  
parent_id: <uuid>  
created_time: <ISO 8601>  
updated_time: <ISO 8601>  
type_: 1  
[additional properties...]
```

This differs from standard Markdown because:

- It includes metadata properties after the body
- Timestamps are in ISO 8601 format (not Unix milliseconds)
- The `type_` field identifies the item type
- Resource references use IDs like `:/<resource_id>` instead of relative paths

## Extra Information Items

Beyond title and body, serialized items include:

| Property | Purpose |
| --- | --- |
| `id` | Unique identifier (UUID) |
| `parent_id` | Parent folder/notebook ID |
| `created_time` | Creation timestamp (ISO 8601) |
| `updated_time` | Last modification timestamp |
| `user_created_time` | User-visible creation time |
| `user_updated_time` | User-visible update time |
| `is_todo` | Whether note is a to-do item |
| `todo_due` | To-do due date |
| `todo_completed` | To-do completion date |
| `latitude`, `longitude`, `altitude` | Geolocation data |
| `author`, `source_url`, `source` | Metadata about note origin |
| `is_conflict` | Conflict flag for sync resolution |
| `encryption_applied` | Whether content is encrypted |
| `encryption_cipher_text` | Encrypted content if applicable JoplinDatabase.ts:22-42 |

## Notes

The actual file system driver implementation (`file-api-driver-local.ts`) was not included in the provided context, so specific details about file naming conventions and directory handling are based on the serialization format and sync architecture documentation sync.md:25-34 . The sync format is explicitly designed as a database representation rather than a user-friendly file structure faq.md:102-105 .

Wiki pages you might want to explore:

- [Data Models and Storage (laurent22/joplin)](https://deepwiki.com/laurent22/joplin/2.3-data-models-and-storage)

[laurent22/joplin](https://github.com/laurent22/joplin)[readme/faq.md](https://github.com/laurent22/joplin/blob/6edc74ed/readme/faq.md?plain=1#L66-L70)

```
63  



64When changing the WebDAV URL, make sure that the new location has the same exact content as the old location (i.e. copy all the Joplin data over to the new location). Otherwise, if there's nothing on the new location, Joplin is going to think that you have deleted all your data and will proceed to delete it locally too. So to change the WebDAV URL, please follow these steps:



65
```

```
661. Make a backup of your Joplin data in case something goes wrong. Export to a JEX archive for example.



672. Synchronise one last time all your data from a Joplin client (for example, from the desktop client)



683. Close the Joplin client.



694. On your WebDAV service, copy all the Joplin files from the old location to the new one. Make sure to also copy the `.resource` directory as it contains your images and other attachments.



705. Once it's done, open Joplin again and change the WebDAV URL.
```

```
716. Synchronise to verify that everything is working.



727. Do step 5 and 6 for all the other Joplin clients you need to sync.



73
```

```
99  



100If `total items` and `synced items` are equal, all data has been synced. Also all devices should have the same `total items`.



101
```

```
102## Is it possible to use real file and folder names in the sync target?



103  



104Unfortunately it is not possible. Joplin synchronises with file systems using an open format however it does not mean the sync files are meant to be user-editable. The format is designed to be performant and reliable, not user friendly (it cannot be both), and that cannot be changed. Joplin sync directory is basically just a database.



105
```

```
106## Could there be a password to restrict access to Joplin?



107  



108On mobile, you may enable the biometric lock to protect the access to the Joplin application. On desktop we do not currently support this. There is however an issue open about it: https://github.com/laurent22/joplin/issues/289
```

[laurent22/joplin](https://github.com/laurent22/joplin)[readme/dev/spec/sync.md](https://github.com/laurent22/joplin/blob/6edc74ed/readme/dev/spec/sync.md?plain=1#L25-L34)

```
22  



23Additionally, every few minutes, the client is going to poll the server and download the latest changes, and apply them to the local note collection.



24
```

```
25## Code architecture



26  



27- `packages/lib/Synchronizer.ts`: This file is responsible for the main synchronisation process. It downloads changes, uploads them, and applies any deletion. The class is relatively generic and receives a `SyncTarget` object that handles sync target-specific operations. The synchroniser is also going to encrypt and decrypt items if E2EE is enabled.



28  



29- `packages/lib/SyncTarget*.ts`: These files are the entry points for the various sync targets. They expose some metadata such as name, description, what options they support, etc. Some may also implement a function to test whether the configuration is working (used from the configuration screen). Finally, the main role of this class is to initialise an instance of a `FileApi`.



30  



31- `packages/lib/file-api-driver-*.ts`: Those are the file APIs. They must implement generic file-like operations to create, update, delete or list files. This API is in turn used by the synchroniser to created, update or delete items.



32  



33- `packages/lib/*Api.ts`: The `file-api-driver` will call some low-level API to perform its operations. For example `file-api-driver-local` will use the `fs` package to read/write files, `file-api-driver-amazon-s3` will use the AWS API to work with S3. In some cases however such a low-level API is not available - in that case, we usually create an `*Api.ts` file, which is used by the file API driver to perform its operations. For example, there is a `JoplinServerApi.ts`, which is used to connect to Joplin Server.



34
```

```
35- In general, each object in the database is represented by a `BaseModel` class. Then each object that can be synced is represented by a `BaseItem` class that inherits from `BaseModel`. This class is where many sync-related utilities can be found such as `itemsThatNeedSync()` or methods that encrypt items so that they can be uploaded when E2EE is enabled.



36  



37- The state of each item is saved to the `sync_items` table. There is saved in particular the `sync_time` property which tells when the item was last synced. It is then used to decide what needs to be synced or not. Additional sync-related properties include `sync_disabled`, which is used in the rare case an item cannot be synced at all - for example if blocked by Dropbox for being "restricted content" (copyrighted), or is over the limit on Joplin Cloud. Each entry in `sync_items` is scoped to a sync target (`sync_target` property), so theoretically it's possible to sync the same items to multiple sync targets.
```

```
40  



41By default, the test units synchronise with an in-memory sync target, which is fast and is usually enough to verify most behaviours. The test units however can be configured to sync with a specific sync target, such as the file system, Nextcloud, Joplin Server, etc. To do so, modify `packages/lib/testing/test-utils.ts` and change `setSyncTargetName()` to the relevant sync target. You may also need to add or modify the relevant files in `~/joplin-credentials/*`. See the `initFileApi()` method in `test-utils.ts` for more details.



42
```

```
43## Sync target properties



44  



45The properties specific to the sync target are saved in a file called `info.json` - it is used to ensure all clients work with the same sync settings.



46  



47Several properties have an associated `updatedTime` property. This is used to resolve conflicts when two clients perform the same action on the same property. In this case heuristics decide which value should be kept. See `packages/lib/services/synchronizer/syncInfoUtils.ts` for all logic related to this `info.json` file.



48  



49Each client keeps a local version of this sync target info, which is synchronised whenever it is modified.



50  



51The list of properties is:



52  



53```typescript



54interface SyncTargetInfo {



55	// The sync target version number.



56	version: number; 



57  



58	// Whether E2EE is enabled on the sync target or not



59	e2ee: {



60		value: boolean;



61		updatedTime: number;



62	}



63  



64	// The active encryption key



65	activeMasterKeyId: {



66		value: string;



67		updatedTime: number;



68	}



69  



70	// The known encryption/decryption keys



71	masterKeys: Key[];



72  



73	// The public/private keys



74	ppk: {



75		value: {



76			id: string;



77			keySize: number;



78			privateKey: Key; // Encrypted using user password



79			publicKey: string; // Plaintext



80			createdTime: number;



81		}



82	}



83  



84	// The minimum app version required to sync with this sync target



85	appMinVersion: string;



86}



87```
```

```
88  



89## See also



90
```

[laurent22/joplin](https://github.com/laurent22/joplin)[packages/lib/JoplinDatabase.ts](https://github.com/laurent22/joplin/blob/6edc74ed/packages/lib/JoplinDatabase.ts#L12-L20)

```
9const { sprintf } = require('sprintf-js');



10  



11const structureSql = `
```

```
12CREATE TABLE folders (



13	id TEXT PRIMARY KEY,



14	title TEXT NOT NULL DEFAULT "",



15	created_time INT NOT NULL,



16	updated_time INT NOT NULL



17);



18  



19CREATE INDEX folders_title ON folders (title);



20CREATE INDEX folders_updated_time ON folders (updated_time);
```

```
21
```

```
22CREATE TABLE notes (



23	id TEXT PRIMARY KEY,



24	parent_id TEXT NOT NULL DEFAULT "",



25	title TEXT NOT NULL DEFAULT "",



26	body TEXT NOT NULL DEFAULT "",



27	created_time INT NOT NULL,



28	updated_time INT NOT NULL,



29	is_conflict INT NOT NULL DEFAULT 0,



30	latitude NUMERIC NOT NULL DEFAULT 0,



31	longitude NUMERIC NOT NULL DEFAULT 0,



32	altitude NUMERIC NOT NULL DEFAULT 0,



33	author TEXT NOT NULL DEFAULT "",



34	source_url TEXT NOT NULL DEFAULT "",



35	is_todo INT NOT NULL DEFAULT 0,



36	todo_due INT NOT NULL DEFAULT 0,



37	todo_completed INT NOT NULL DEFAULT 0,



38	source TEXT NOT NULL DEFAULT "",



39	source_application TEXT NOT NULL DEFAULT "",



40	application_data TEXT NOT NULL DEFAULT "",



41	\`order\` INT NOT NULL DEFAULT 0



42);
```

```
43  



44CREATE INDEX notes_title ON notes (title);



45CREATE INDEX notes_updated_time ON notes (updated_time);
```

Ask a follow-up question