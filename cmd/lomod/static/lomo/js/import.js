/*
 * jQuery File Upload Demo
 * https://github.com/blueimp/jQuery-File-Upload
 *
 * Copyright 2010, Sebastian Tschan
 * https://blueimp.net
 *
 * Licensed under the MIT license:
 * https://opensource.org/licenses/MIT
 */

/* global $ */

$(function() {
  'use strict';

  if (sessionStorage.getItem("token") === null) {
    document.location.href = '/';
  }

  $('a#logout').text(polyglot.t("Logout") + sessionStorage.getItem("username"))
  $('a#logout').click(function() {
    sessionStorage.removeItem("token");
    sessionStorage.removeItem("userid");
    sessionStorage.removeItem("username");
    document.location.href = '/';
  });

  $.ajaxSetup({
    headers: {
        "Authorization": "token=" + sessionStorage.getItem("token")
    }
  });

  // Serialize album work so a large folder tree does not create thousands of
  // simultaneous API requests or race when several folders share a name.
  var albumQueue = $.Deferred().resolve().promise();
  var albumMap;
  var pendingAlbums = 0;
  var pendingChecks = 0;
  var albumFailures = 0;
  var assignedAlbums = 0;
  var folderSelection;
  var selectionID;
  var albumTitles = new WeakMap();
  var $upload = $('#fileupload');
  var $preview = $('#folder-import-preview');

  function relativePath(file) {
    return file.webkitRelativePath || (file.relativePath ? file.relativePath + file.name : '');
  }

  function settingsKey() {
    return 'lomorage:last-folder-import:' + CONFIG.getServiceUrl() + ':' + sessionStorage.getItem('username');
  }

  function restoreFolderSettings(files) {
    var entries = files.map(function(file) {
      return [relativePath(file) || file.name, file.size, file.lastModified];
    });
    entries.sort(function(a, b) { return a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0; });
    selectionID = CryptoJS.SHA1(JSON.stringify(entries)).toString();
    try {
      var saved = JSON.parse(localStorage.getItem(settingsKey()));
      if (saved && saved.selectionID === selectionID) {
        $('#folder-album-mode').val(saved.mode);
        $('#folder-source').val(saved.source);
      } else {
        $('#folder-album-mode').val('path');
        $('#folder-source').val('');
      }
    } catch (ignored) { /* Storage may be unavailable in private browsing. */ }
  }

  function previewFolders() {
    var leafOnly = $('#folder-album-mode').val() === 'leaf';
    var source = $('#folder-source').val().trim();
    var groups = new Map();
    $('#folder-source-label').prop('hidden', leafOnly);
    folderSelection.forEach(function(file) {
      var directory = relativePath(file).split('/').filter(Boolean).slice(0, -1);
      if (!directory.length) return;
      var title = leafOnly ? directory[directory.length - 1] : (source ? [source].concat(directory) : directory).join(' / ');
      albumTitles.set(file, title);
      if (!groups.has(title)) groups.set(title, {count: 0, paths: new Set()});
      var group = groups.get(title);
      group.count++;
      group.paths.add(directory.join('/'));
    });
    var $list = $('#folder-import-albums').empty();
    var collisions = 0;
    groups.forEach(function(group, title) {
      var message = title + ' (' + group.count + ' files)';
      if (group.paths.size > 1) {
        collisions++;
        message += ' — combines ' + Array.from(group.paths).join(', ');
      }
      $('<li/>').text(message).appendTo($list);
    });
    var summary = folderSelection.length + ' files selected, ' + groups.size + ' albums.';
    if (collisions) {
      summary += ' ' + collisions + ' albums will combine multiple folders.';
      $list.parent().prop('open', true);
    }
    $('#folder-import-summary').text(summary);
  }

  $upload.on('fileuploadchange fileuploaddrop', function(e, data) {
    if (!data.files.some(function(file) { return relativePath(file).indexOf('/') !== -1; })) return;
    e.preventDefault();
    folderSelection = data.files;
    restoreFolderSettings(folderSelection);
    previewFolders();
    $preview.prop('hidden', false);
  });
  $('#folder-album-mode, #folder-source').on('change input', function() {
    if (folderSelection) previewFolders();
  });
  $('#folder-import-discard').on('click', function() {
    folderSelection = null;
    $preview.prop('hidden', true);
  });
  $('#folder-import-start').on('click', function() {
    if (!folderSelection) return;
    var files = folderSelection;
    try {
      localStorage.setItem(settingsKey(), JSON.stringify({
        selectionID: selectionID,
        mode: $('#folder-album-mode').val(),
        source: $('#folder-source').val()
      }));
    } catch (ignored) { /* Import still works without local storage. */ }
    folderSelection = null;
    $preview.prop('hidden', true);
    $upload.fileupload('add', {files: files, resumeFolderUpload: true});
  });

  function status() {
    $('#folder-import-status').text('Album assignments: ' + assignedAlbums + ' complete, ' + pendingAlbums + ' pending, ' + albumFailures + ' failed. Checking uploads: ' + pendingChecks + '. Keep this page open until uploads and assignments finish.');
  }
  function api(path, method, body) {
    return $.ajax({url: CONFIG.getServiceUrl() + path, type: method, contentType: 'application/json', dataType: method === 'GET' || path === '/album' ? 'json' : 'text', data: body === undefined ? undefined : JSON.stringify(body)});
  }
  function albumFor(title) {
    var loaded = albumMap ? $.Deferred().resolve().promise() : api('/album', 'GET').then(function(result) {
      albumMap = Object.create(null);
      (result.Albums || []).forEach(function(album) { if (!albumMap[album.Title]) albumMap[album.Title] = album.ID; });
    });
    return loaded.then(function() {
      if (albumMap[title]) return albumMap[title];
      return api('/album', 'POST', {Title: title}).then(function(album) {
        albumMap[title] = album.ID;
        return album.ID;
      });
    });
  }
  function assignFolder(file, asset) {
    var title = albumTitles.get(file);
    if (!title) return;
    var path = relativePath(file);
    pendingAlbums++;
    status();
    albumQueue = albumQueue.then(function() {
      if (!asset || !asset.Hash) return $.Deferred().reject().promise();
      return albumFor(title).then(function(id) {
        return api('/asset/album/' + encodeURIComponent(asset.Hash), 'GET').then(function(result) {
          if ((result.Albums || []).some(function(a) { return a.ID === id; })) return;
          return api('/album/' + id + '/assets', 'POST', [asset.Hash]);
        });
      });
    }).then(function() { assignedAlbums++; }, function() {
      albumFailures++;
      // Preserve the path so failures can be found and retried by the user.
      var row = $('<li/>').text(path + ' — album assignment failed; select this folder again to retry.');
      $('#folder-import-errors').append(row);
    }).always(function() { pendingAlbums--; status(); });
  }
  $('#fileupload').on('fileuploaddone', function(e, data) {
    assignFolder(data.files[0], data.result);
  }).on('fileuploadfail', function(e, data) {
    // Existing assets are returned with HTTP 409 and still need album membership.
    var existing = data.jqXHR && data.jqXHR.responseJSON;
    if (!existing && data.jqXHR && data.jqXHR.status === 409) {
      try { existing = JSON.parse(data.jqXHR.responseText); } catch (ignored) { /* Show the upload error. */ }
    }
    if (data.jqXHR && data.jqXHR.status === 409 && existing && existing.Hash && existing.Name) {
      assignFolder(data.files[0], existing);
      // The file is already in the library; render it as a completed upload
      // instead of showing the widget's misleading "File already exists" error.
      e.preventDefault();
      data.result = existing;
      $('#fileupload').fileupload('option', 'done').call(this, $.Event('fileuploaddone'), data);
    } else if (data.jqXHR && data.jqXHR.status === 0 && data.errorThrown !== 'abort') {
      // The server can close a duplicate upload before the browser finishes
      // sending its body, hiding its 409 response. Confirm the hash with HEAD
      // before treating the interrupted request as an existing asset.
      var match = /\/asset\/([a-f0-9]{40})(?:\?|$)/i.exec(data.url || '');
      if (!match) return;
      e.preventDefault();
      var form = this;
      pendingChecks++;
      status();
      $.ajax({url: CONFIG.getServiceUrl() + '/asset/' + match[1], type: 'HEAD'}).done(function(result, textStatus, xhr) {
        if (xhr.status !== 200) {
          $('#fileupload').fileupload('option', 'fail').call(form, $.Event('fileuploadfail'), data);
          return;
        }
        var asset = {Hash: match[1], Name: data.files[0].name, Existing: true};
        assignFolder(data.files[0], asset);
        data.result = asset;
        $('#fileupload').fileupload('option', 'done').call(form, $.Event('fileuploaddone'), data);
      }).fail(function() {
        $('#fileupload').fileupload('option', 'fail').call(form, $.Event('fileuploadfail'), data);
      }).always(function() { pendingChecks--; status(); });
    }
  });
  window.addEventListener('beforeunload', function(e) {
    if (pendingAlbums || pendingChecks || $('#fileupload').fileupload('active')) {
      e.preventDefault();
      e.returnValue = '';
    }
  });

  // Initialize the jQuery File Upload widget:
  $('#fileupload').fileupload({
    // Uncomment the following to send cross-domain cookies:
    //xhrFields: {withCredentials: true},
    url: CONFIG.getUploadUrl()
  });

  // Enable iframe cross-domain access via redirect option:
  $('#fileupload').fileupload(
    'option',
    'redirect',
    window.location.href.replace(/\/[^/]*$/, '/cors/result.html?%s')
  );

  $('#fileupload').fileupload('option', {
    multipart: false,
    // Enable image resizing, except for Android and Opera,
    // which actually support image resizing, but fail to
    // send Blob objects via XHR requests:
    disableImageResize: /Android(?!.*Chrome)|Opera/.test(
      window.navigator.userAgent
    ),
    autoUpload: true,
    limitConcurrentUploads: 2,
    maxFileSize: 100*1024*1024*1024,
    //acceptFileTypes: /(\.|\/)(gif|jpe?g|png)$/i,

    getFilesFromResponse: function(data) {
      if (data.result) {
        var media_type = data.files[0].type
        if (media_type === 'video/quicktime') {
          media_type = 'video/mp4'
        }
        if (data.result.Existing) return [{name: data.files[0].name, size: data.files[0].size, type: media_type}];
        return [{
          name: data.result.Name,
          size: data.files[0].size,
          type: media_type,
          url: CONFIG.getAssetUrl(data.result.Name),
          thumbnailUrl: CONFIG.getPreviewUrl(data.result.Name),
          deleteUrl: CONFIG.getAssetUrl(data.result.Name),
          deleteType: 'DELETE'
        }];
      }
      return [];
    },
  });
  // Upload server status check for browsers with CORS support:
  if ($.support.cors) {
    $.ajax({
      type: 'HEAD'
    }).fail(function() {
      $('<div class="alert alert-danger"/>')
        .text('Upload server currently unavailable - ' + new Date())
        .appendTo('#fileupload');
    });
  }
});
